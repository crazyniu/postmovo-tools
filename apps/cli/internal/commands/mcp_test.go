package commands

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheBridgeSignsInLikeTheOtherCommands(t *testing.T) {
	useOwnSettings(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"id":1,"result":"`+r.Header.Get("Authorization")+" "+r.URL.Path+`"}`)
	}))
	defer server.Close()
	run := func(input string, args ...string) (int, string, string) {
		var out, messages strings.Builder
		code := runMCP(t.Context(), "test", args, strings.NewReader(input), &out, &messages)
		return code, out.String(), messages.String()
	}
	const request = `{"id":1,"method":"tools/list"}` + "\n"
	if code, out, messages := run(request); code != 1 || out != "" || !strings.Contains(messages, "postmovo auth login") {
		t.Errorf("without a key: %d %q %q", code, out, messages)
	}
	t.Setenv("POSTMOVO_TOKEN", "op_test")
	if code, out, _ := run(request, "--instance", server.URL); code != 0 || out != `{"id":1,"result":"Bearer op_test /mcp"}`+"\n" {
		t.Errorf("with a key: %d %q", code, out)
	}
	if code, out, _ := run("", "--print-endpoint"); code != 0 || out != "https://app.postmovo.com/mcp\n" {
		t.Errorf("--print-endpoint: %d %q", code, out)
	}
	if code, _, messages := run("", "--wrong"); code != 2 || !strings.Contains(messages, "--wrong") {
		t.Errorf("a wrong flag: %d %q", code, messages)
	}
}
