// Package api talks to the HTTP API of PostMovo.
package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	apiPrefix       = "/api/v1"
	requestTimeout  = time.Minute
	maxErrorBody    = 64 << 10
	maxErrorMessage = 300
)

// Client sends requests to one PostMovo address.
type Client struct {
	// UserAgent names the program and its version to the server.
	UserAgent string
	// UploadProgress hears how much of a file was sent.
	UploadProgress func(sent, total int64)

	address string
	origin  *url.URL
	invalid error
	token   string
	http    *http.Client
}

// New makes a client. A wrong address is reported by the first request.
func New(address, token string) *Client {
	client := &Client{UserAgent: "postmovo-cli", token: token, http: &http.Client{
		// A redirect would carry the key to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	client.address, client.invalid = CheckAddress(address)
	if client.invalid == nil {
		client.origin, client.invalid = parseSafe(client.address)
	}
	return client
}

// CheckAddress returns the address without a slash at its end, or says why no
// key may be sent there.
func CheckAddress(address string) (string, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	parsed, err := parseSafe(address)
	if err != nil {
		return "", err
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("the address %s must not have a ? or # in it", address)
	}
	return address, nil
}

// parseSafe reads an address and refuses one that would show a key to others.
func parseSafe(address string) (*url.URL, error) {
	parsed, err := url.Parse(address)
	// The errors here are never those of net/url: it uses the same type for a
	// broken connection, whose result is unknown.
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return nil, errors.New("the address of PostMovo must look like https://app.postmovo.com")
	}
	if parsed.User != nil {
		return nil, errors.New("the address of PostMovo must not have a user name or password in it")
	}
	if parsed.Scheme == "https" || parsed.Scheme == "http" && isLoopback(parsed.Hostname()) {
		return parsed, nil
	}
	return nil, fmt.Errorf("the address %s must begin with https://; http:// is only for this computer", address)
}

func isLoopback(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

// answerFacts is what an answer says beside its body.
type answerFacts struct {
	Status int
	Header http.Header
}

// Call sends a request to a path of the API. It returns the answer unchanged,
// {} for an empty one, and a view of the fields the caller needs.
func Call[T any](ctx context.Context, client *Client, method, path string, query url.Values, body any) (json.RawMessage, *T, error) {
	path = apiPrefix + path
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	var raw json.RawMessage
	view := new(T)
	if err := client.send(ctx, method, path, body, &raw); err != nil {
		return nil, nil, err
	}
	if onView != nil {
		onView(method, path, view)
	}
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
		_ = json.Unmarshal(raw, view) // an object is empty, a list has nothing
		return raw, view, nil
	}
	if err := json.Unmarshal(raw, view); err != nil {
		return nil, nil, &interruptedResponse{fmt.Errorf("the answer of the server has another form than expected: %w", err)}
	}
	return raw, view, nil
}

// onView lets the contract test see what is read from which answer.
var onView func(method, path string, view any)

// Remove deletes what a whole path names.
func (c *Client) Remove(ctx context.Context, path string, out any) error {
	return c.send(ctx, http.MethodDelete, path, nil, out)
}

// Raw sends a request and returns the answer as it came. It may be a file.
func (c *Client) Raw(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	if method == http.MethodGet && allPages(ctx) {
		var list json.RawMessage
		err := c.getAllPages(ctx, apiPrefix+path, &list)
		return list, err
	}
	var data []byte
	err := c.send(ctx, method, apiPrefix+path, body, &data)
	return data, err
}

// Download reads the file at a whole path.
func (c *Client) Download(ctx context.Context, path string) ([]byte, error) {
	var data []byte
	err := c.send(ctx, http.MethodGet, path, nil, &data)
	return data, err
}

// send repeats a keyed write while its result is unknown.
func (c *Client) send(ctx context.Context, method, path string, body, out any) error {
	if method == http.MethodGet {
		if _, file := out.(*[]byte); allPages(ctx) && !file {
			return c.getAllPages(ctx, path, out)
		}
	}
	for attempt := 1; ; attempt++ {
		_, err := c.sendOnce(ctx, method, path, body, out)
		if err == nil || method == http.MethodGet || !requestName(ctx).repeats || attempt == keyedAttempts || !Interrupted(err) {
			return err
		}
		if !pause(ctx, time.Duration(attempt)*keyedRetryDelay) {
			return err
		}
	}
}

// pause waits and reports false when the caller gave up meanwhile.
func pause(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// sendOnce makes one request. A body and an answer of bytes stay as they are,
// everything else is JSON.
func (c *Client) sendOnce(ctx context.Context, method, path string, body, out any) (*answerFacts, error) {
	data, isBytes := body.([]byte)
	if body != nil && !isBytes {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	ctx, stop := context.WithTimeout(ctx, requestTimeout)
	defer stop()
	request, err := c.newRequest(ctx, method, path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if data != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if key := requestName(ctx).key; key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	if onView != nil {
		onView(method, path, out)
	}
	meta, answer, err := c.do(request)
	if err != nil || len(answer) == 0 || out == nil {
		return meta, err
	}
	if file, wanted := out.(*[]byte); wanted {
		*file = answer
		return meta, nil
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return nil, &interruptedResponse{fmt.Errorf("the answer is not JSON (%s): %w", shorten(answer), err)}
	}
	return meta, nil
}

// newRequest addresses a path of the server or a whole address. Only the
// server itself ever gets the key.
func (c *Client) newRequest(ctx context.Context, method, target string, body io.Reader) (*http.Request, error) {
	if c.invalid != nil {
		return nil, c.invalid
	}
	ours := strings.HasPrefix(target, "/")
	if ours {
		target = c.address + target
	} else {
		parsed, err := parseSafe(target)
		if err != nil {
			return nil, fmt.Errorf("the server named an address that is not safe to use: %w", err)
		}
		ours = parsed.Scheme == c.origin.Scheme && strings.EqualFold(parsed.Host, c.origin.Host)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("the request cannot be sent: %v", err)
	}
	request.Header.Set("User-Agent", c.UserAgent)
	if ours && c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	return request, nil
}

// do sends a request and reads the whole answer.
func (c *Client) do(request *http.Request) (*answerFacts, []byte, error) {
	response, err := c.http.Do(request)
	if err != nil {
		recordCommandWrite(request.Context(), request.Method, 0)
		return nil, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	recordCommandWrite(request.Context(), request.Method, response.StatusCode)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBody))
		return nil, nil, ReadError(response, body)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, nil, &interruptedResponse{fmt.Errorf("the answer broke off: %w", err)}
	}
	return &answerFacts{Status: response.StatusCode, Header: response.Header}, body, nil
}

// Error is the refusal of a server.
type Error struct {
	StatusCode                   int
	Code, Title, Detail, Message string
	Issues                       []ErrorIssue
	RetryAfter                   time.Duration
}

// ErrorIssue names one field and what is wrong with it.
type ErrorIssue struct {
	Location string `json:"location"`
	Message  string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, cmp.Or(e.Detail, e.Message, e.Title, http.StatusText(e.StatusCode)))
}

// ReadError makes an error of an answer that is no success.
func ReadError(response *http.Response, body []byte) *Error {
	answer := &Error{StatusCode: response.StatusCode}
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
		answer.RetryAfter = time.Duration(seconds) * time.Second
	}
	if target := response.Header.Get("Location"); target != "" && response.StatusCode < 400 {
		answer.Message = fmt.Sprintf("the server sends requests on to %s; use that address", shorten([]byte(target)))
		return answer
	}
	var problem struct {
		Code    string       `json:"code"`
		Title   string       `json:"title"`
		Detail  string       `json:"detail"`
		Message string       `json:"message"`
		Errors  []ErrorIssue `json:"errors"`
	}
	if json.Unmarshal(body, &problem) == nil {
		answer.Code, answer.Title, answer.Detail, answer.Message, answer.Issues = problem.Code, problem.Title, problem.Detail, problem.Message, problem.Errors
	}
	if answer.Title+answer.Detail+answer.Message == "" {
		answer.Message = shorten(body)
	}
	return answer
}

// shorten makes one short line of an answer that is not for people, such as
// the page of a proxy.
func shorten(body []byte) string {
	text := []rune(strings.Join(strings.Fields(strings.ToValidUTF8(string(body), "?")), " "))
	if len(text) > maxErrorMessage {
		return string(text[:maxErrorMessage]) + "..."
	}
	return string(text)
}

// Healthy asks whether the server answers.
func (c *Client) Healthy(ctx context.Context) error {
	_, health, err := Call[struct {
		Status string `json:"status"`
	}](ctx, c, http.MethodGet, "/health", nil, nil)
	if err == nil && health.Status != "ok" {
		err = fmt.Errorf("the server reports %q instead of ok", health.Status)
	}
	return err
}

// CheckReady asks whether the server can work, and returns the state of its database.
func (c *Client) CheckReady(ctx context.Context) (string, error) {
	_, ready, err := Call[struct {
		Status   string `json:"status"`
		Database string `json:"database"`
	}](ctx, c, http.MethodGet, "/ready", nil, nil)
	if err != nil {
		return "", err
	}
	if ready.Status != "ready" || ready.Database != "ok" {
		err = fmt.Errorf("the server reports %q with the database %q", ready.Status, ready.Database)
	}
	return ready.Database, err
}
