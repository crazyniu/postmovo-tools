package bridge

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// carry runs the bridge over an input against a server.
func carry(t *testing.T, input string, answer http.HandlerFunc) (string, error) {
	t.Helper()
	server := httptest.NewServer(answer)
	defer server.Close()
	endpoint, err := Endpoint(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err = New(endpoint, "op_test", "postmovo-mcp/test").Run(t.Context(), strings.NewReader(input), &out)
	return out.String(), err
}

// echo answers with the ID of the request and its method.
func echo(w http.ResponseWriter, r *http.Request) {
	asked := read(r)
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, "{\"jsonrpc\":\"2.0\",\n\"id\":%s,\"result\":\"%s\"}", asked.ID, asked.Method)
}

func read(r *http.Request) message {
	var asked message
	data, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(data, &asked)
	return asked
}

func sorted(lines string) []string {
	found := strings.Split(strings.TrimSpace(lines), "\n")
	slices.Sort(found)
	return found
}

func TestAnAnswerGoesBackAsTheRequestCame(t *testing.T) {
	out, err := carry(t, "\n"+`{"id":1,"method":"one"}`+"\r\n\n"+`{"id":"a/2","method":"two"}`, echo)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`{"jsonrpc":"2.0","id":"a/2","result":"two"}`, `{"jsonrpc":"2.0","id":1,"result":"one"}`}
	if got := sorted(out); !slices.Equal(got, want) {
		t.Errorf("lines = %q", got)
	}
	body := `{"id":3,"method":"grüße"}`
	out, err = carry(t, fmt.Sprintf("content-length: %d\r\nContent-Type: application/json\r\n\r\n%s", len(body), body), echo)
	answer := "{\"jsonrpc\":\"2.0\",\n\"id\":3,\"result\":\"grüße\"}"
	if err != nil || out != fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(answer), answer) {
		t.Errorf("with a length = %q, %v", out, err)
	}
}

func TestAnInputThatEndsInsideOfAMessageIsAnError(t *testing.T) {
	for _, input := range []string{`{"id":1,"meth`, "Content-Length: 90\r\n\r\n{\"id\":1}", "Content-Length: 90\r\n"} {
		if out, err := carry(t, input, echo); err == nil || out != "" {
			t.Errorf("%q = %q, %v", input, out, err)
		}
	}
}

func TestNobodyAnswersANotification(t *testing.T) {
	for name, status := range map[string]int{"taken": http.StatusAccepted, "failed": http.StatusInternalServerError} {
		out, err := carry(t, `{"method":"notifications/initialized"}`+"\n", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		if err != nil || out != "" {
			t.Errorf("%s: %q, %v", name, out, err)
		}
	}
}

func TestAFailureIsTheAnswerToItsRequest(t *testing.T) {
	refusal := `{"jsonrpc":"2.0","id":"a","error":{"code":-32602,"message":"no such tool"}}`
	for _, test := range []struct {
		name   string
		status int
		answer string
		want   string
	}{
		{"a page of a proxy", 502, "<html>Bad gateway", `{"error":{"code":-32000,"message":"HTTP 502: <html>Bad gateway"},"id":"a","jsonrpc":"2.0"}`},
		{"a refusal of MCP itself", 400, refusal, refusal},
		{"no JSON", 200, "fine", `{"error":{"code":-32000,"message":"the answer of the server is not JSON"},"id":"a","jsonrpc":"2.0"}`},
	} {
		out, err := carry(t, `{"id":"a","method":"tools/call"}`+"\n", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_, _ = io.WriteString(w, test.answer)
		})
		out = strings.ReplaceAll(out, `\u003c`, "<")
		out = strings.ReplaceAll(out, `\u003e`, ">")
		if err != nil || strings.TrimSpace(out) != test.want {
			t.Errorf("%s: %s, %v", test.name, out, err)
		}
	}
	out, err := carry(t, "hello\n"+`{"id":1,"method":"one"}`+"\n", echo)
	if err != nil || !strings.Contains(out, `"code":-32700`) || !strings.Contains(out, `"result":"one"`) {
		t.Errorf("after a line that is no JSON: %s, %v", out, err)
	}
}

func TestEveryMessageOfAnEventStreamIsPassedOn(t *testing.T) {
	stream := func(events string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if accept := r.Header.Get("Accept"); !strings.Contains(accept, "text/event-stream") {
				t.Errorf("Accept = %s", accept)
			}
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			_, _ = io.WriteString(w, events)
		}
	}
	progress := "event: message\ndata: {\"method\":\"notifications/progress\"}\n\n: ping\n\n"
	out, err := carry(t, `{"id":1,"method":"tools/call"}`+"\n", stream(progress+"id: 7\r\ndata: {\"id\":1,\r\ndata: \"result\":{}}\r\n\r\n"))
	if want := "{\"method\":\"notifications/progress\"}\n{\"id\":1,\"result\":{}}\n"; err != nil || out != want {
		t.Errorf("events = %q, %v", out, err)
	}
	out, err = carry(t, `{"id":1,"method":"tools/call"}`+"\n", stream(progress))
	if err != nil || !strings.Contains(out, "broke off") {
		t.Errorf("a stream without the answer = %q, %v", out, err)
	}
}

func TestTheAgreedVersionGoesWithEveryLaterMessage(t *testing.T) {
	var versions []string
	_, err := carry(t, `{"id":1,"method":"initialize"}`+"\n"+`{"method":"notifications/initialized"}`+"\n"+`{"id":2,"method":"tools/list"}`+"\n", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer op_test" || r.Header.Get("User-Agent") != "postmovo-mcp/test" {
			t.Errorf("request to %s with %v", r.URL, r.Header)
		}
		versions = append(versions, r.Header.Get("MCP-Protocol-Version"))
		_, _ = fmt.Fprintf(w, `{"id":%d,"result":{"protocolVersion":"2025-06-18"}}`, len(versions))
	})
	if want := []string{"", "2025-06-18", "2025-06-18"}; err != nil || !slices.Equal(versions, want) {
		t.Errorf("versions = %q, %v", versions, err)
	}
}

// Since 2026-07-28 a server refuses a message whose headers do not say what the message says.
func TestAMessageThatNamesItsVersionRepeatsItselfInTheHeaders(t *testing.T) {
	const meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`
	for message, want := range map[string][]string{
		`{"id":1,"method":"tools/list","params":{` + meta + `}}`:                                {"2026-07-28", "tools/list", ""},
		`{"id":1,"method":"tools/call","params":{"name":"list_posts",` + meta + `}}`:            {"2026-07-28", "tools/call", "list_posts"},
		`{"id":1,"method":"resources/read","params":{"uri":"ui://postmovo/plan",` + meta + `}}`: {"2026-07-28", "resources/read", "ui://postmovo/plan"},
		`{"id":1,"method":"tools/call","params":{"name":"grüße",` + meta + `}}`:                 {"2026-07-28", "tools/call", "=?base64?Z3LDvMOfZQ==?="},
		`{"id":1,"method":"tools/call","params":{"name":"list_posts"}}`:                         {"", "", ""},
	} {
		_, err := carry(t, message+"\n", func(w http.ResponseWriter, r *http.Request) {
			if got := []string{r.Header.Get("MCP-Protocol-Version"), r.Header.Get("Mcp-Method"), r.Header.Get("Mcp-Name")}; !slices.Equal(got, want) {
				t.Errorf("%s: headers = %q", message, got)
			}
			echo(w, r)
		})
		if err != nil {
			t.Error(err)
		}
	}
}

// A person cancels a long tool while it works.
func TestALongRequestDoesNotHoldUpTheNextMessage(t *testing.T) {
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked := read(r)
		if asked.Method == "notifications/cancelled" {
			close(canceled)
			w.WriteHeader(http.StatusAccepted)
			return
		}
		select {
		case <-canceled:
		case <-time.After(10 * time.Second):
			t.Error("the cancellation waited for the end of the tool")
		}
		_, _ = fmt.Fprintf(w, `{"id":%s,"result":"stopped"}`, asked.ID)
	}))
	defer server.Close()
	in, typed := io.Pipe()
	answers, out := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- New(server.URL+"/mcp", "", "").Run(t.Context(), in, out) }()
	_, _ = io.WriteString(typed, `{"id":1,"method":"tools/call"}`+"\n"+`{"method":"notifications/cancelled"}`+"\n")
	if line, _ := bufio.NewReader(answers).ReadString('\n'); line != `{"id":1,"result":"stopped"}`+"\n" {
		t.Errorf("answer = %q", line)
	}
	_ = typed.Close()
	if err := <-done; err != nil {
		t.Error(err)
	}
}
