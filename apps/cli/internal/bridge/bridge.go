// Package bridge connects a program that speaks MCP over standard input and
// output with the MCP endpoint of PostMovo.
package bridge

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/postmovo/postmovo/apps/cli/internal/api"
)

const (
	maxMessage     = 16 << 20
	requestsAtOnce = 8
	// A tool can work long, for example while a network processes a film.
	requestTimeout = 10 * time.Minute
)

// Bridge carries messages to one endpoint.
type Bridge struct {
	endpoint, token, userAgent string
	http                       *http.Client

	version atomic.Value // the string of the protocol, from the answer to initialize
	writing sync.Mutex
	out     io.Writer
	broken  error // why out takes nothing any more
}

// Endpoint is the address of MCP on a PostMovo.
func Endpoint(instance string) (string, error) {
	address, err := api.CheckAddress(instance)
	return address + "/mcp", err
}

// New makes a bridge. The endpoint comes from Endpoint, which refuses an
// address that a key must not be sent to.
func New(endpoint, token, userAgent string) *Bridge {
	return &Bridge{endpoint: endpoint, token: token, userAgent: userAgent, http: &http.Client{
		Timeout: requestTimeout,
		// A redirect would carry the key to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// message is what the bridge has to know of a message.
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Name string `json:"name"`
		URI  string `json:"uri"`
		Meta struct {
			Version string `json:"io.modelcontextprotocol/protocolVersion"`
		} `json:"_meta"`
	} `json:"params"`
	Error  json.RawMessage `json:"error"`
	Result struct {
		ProtocolVersion string `json:"protocolVersion"`
	} `json:"result"`
}

func (m message) isRequest() bool { return m.ID != nil && m.Method != "" }

// headers say again what the message says. Since 2026-07-28 every message names its version,
// and a server refuses one whose headers do not agree with it. Before, the version was the
// one that initialize had agreed on.
func (m message) headers(agreed string) map[string]string {
	if m.Params.Meta.Version == "" {
		return map[string]string{"MCP-Protocol-Version": agreed}
	}
	return map[string]string{
		"MCP-Protocol-Version": m.Params.Meta.Version, "Mcp-Method": m.Method, "Mcp-Name": headerText(cmp.Or(m.Params.Name, m.Params.URI)),
	}
}

// headerText writes a value in the form of the protocol when a header cannot carry it as it is.
func headerText(value string) string {
	plain := value == strings.TrimSpace(value) && !strings.HasPrefix(value, "=?base64?") &&
		!strings.ContainsFunc(value, func(char rune) bool { return char < ' ' || char > '~' })
	if plain {
		return value
	}
	return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
}

// Run carries messages until the input ends and every request has its answer.
func (b *Bridge) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	b.out = out
	var running sync.WaitGroup
	err := b.read(ctx, in, &running)
	running.Wait()
	return errors.Join(err, b.broken)
}

func (b *Bridge) read(ctx context.Context, in io.Reader, running *sync.WaitGroup) error {
	places := make(chan struct{}, requestsAtOnce)
	for input := bufio.NewReader(in); ; {
		frame, err := nextFrame(input)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var asked message
		if err := json.Unmarshal(frame.data, &asked); err != nil && !json.Valid(frame.data) {
			b.write(frame, failure(json.RawMessage("null"), -32700, "this is not JSON"))
			continue
		}
		// Requests go side by side, so that a long one does not hold up a
		// notification that cancels it. The answer to initialize names the
		// version that everything after it is sent with.
		if !asked.isRequest() || asked.Method == "initialize" {
			b.carry(ctx, frame, asked)
			continue
		}
		running.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			b.carry(ctx, frame, asked)
		})
	}
}

// carry sends one message and writes what comes back. A failure is told as the
// answer to a request; nobody waits for one to a notification.
func (b *Bridge) carry(ctx context.Context, frame *frame, asked message) {
	if err := b.send(ctx, frame, asked); err != nil && asked.isRequest() {
		b.write(frame, failure(asked.ID, -32000, err.Error()))
	}
}

func (b *Bridge) send(ctx context.Context, frame *frame, asked message) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint, bytes.NewReader(frame.data))
	if err != nil {
		return err
	}
	agreed, _ := b.version.Load().(string)
	headers := asked.headers(agreed)
	maps.Copy(headers, map[string]string{
		"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "User-Agent": b.userAgent,
		"Authorization": "Bearer " + b.token,
	})
	for name, value := range headers {
		if value != "" {
			request.Header.Set(name, value)
		}
	}
	response, err := b.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusAccepted {
		return nil
	}
	body := &limitedReader{from: response.Body, left: maxMessage}
	if kind, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type")); kind == "text/event-stream" && response.StatusCode == http.StatusOK {
		return b.passEvents(frame, asked, body)
	}
	answer, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("the answer broke off: %w", err)
	}
	var given message
	isMessage := json.Unmarshal(answer, &given) == nil
	if response.StatusCode < 200 || response.StatusCode > 299 {
		if isMessage && given.Error != nil && asked.isRequest() && sameID(given.ID, asked.ID) {
			b.write(frame, answer)
			return nil
		}
		return api.ReadError(response, answer)
	}
	if len(bytes.TrimSpace(answer)) == 0 {
		return nil
	}
	if !json.Valid(answer) {
		return errors.New("the answer of the server is not JSON")
	}
	b.pass(frame, asked, answer, given)
	return nil
}

// pass writes an answer and remembers the version it agrees on.
func (b *Bridge) pass(frame *frame, asked message, answer []byte, given message) {
	if asked.Method == "initialize" && given.Result.ProtocolVersion != "" {
		b.version.Store(given.Result.ProtocolVersion)
	}
	b.write(frame, answer)
}

// passEvents writes every message of an event stream.
func (b *Bridge) passEvents(frame *frame, asked message, body io.Reader) error {
	answered := !asked.isRequest()
	var data []string
	for lines := bufio.NewReader(body); ; {
		line, err := lines.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if value, found := strings.CutPrefix(line, "data:"); found {
			data = append(data, strings.TrimPrefix(value, " "))
		}
		if line == "" && len(data) > 0 {
			var given message
			event := []byte(strings.Join(data, "\n"))
			data = nil
			if json.Unmarshal(event, &given) != nil && !json.Valid(event) {
				return errors.New("the answer of the server is not JSON")
			}
			answered = answered || given.Method == "" && sameID(given.ID, asked.ID)
			b.pass(frame, asked, event, given)
		}
		if err == nil {
			continue
		}
		if answered {
			return nil
		}
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return fmt.Errorf("the answer broke off: %w", err)
	}
}

func sameID(one, other json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(one), bytes.TrimSpace(other))
}

func failure(id json.RawMessage, code int, text string) []byte {
	answer, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": text}})
	return answer
}

// limitedReader fails instead of ending when more comes than allowed.
type limitedReader struct {
	from io.Reader
	left int
}

var errTooLarge = fmt.Errorf("a message is larger than %d MB", maxMessage>>20)

func (r *limitedReader) Read(buffer []byte) (int, error) {
	n, err := r.from.Read(buffer)
	if r.left -= n; r.left < 0 {
		return 0, errTooLarge
	}
	return n, err
}
