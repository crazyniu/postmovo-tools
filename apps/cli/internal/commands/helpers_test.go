package commands

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/zalando/go-keyring"
)

// runForOutput runs the program and returns what it prints. The
// settings of the person who runs the tests are not touched.
func runForOutput(t *testing.T, args ...string) (string, error) {
	t.Helper()
	out, _, err := executeRoot(t, args...)
	return out, err
}

func executeRoot(t *testing.T, args ...string) (out, messages string, err error) {
	t.Helper()
	if os.Getenv("POSTMOVO_CONFIG_DIR") == "" {
		useOwnSettings(t)
	}
	var stdout, stderr bytes.Buffer
	root := Root("test")
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	err = root.ExecuteContext(t.Context())
	return stdout.String(), stderr.String(), err
}

func useOwnSettings(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("POSTMOVO_CONFIG_DIR", t.TempDir())
}

const oneWorkspace = `[{"id":"ws-1","name":"My workspace"}]`

// signInServer knows one key, op_right.
func signInServer(t *testing.T, workspaces string) *httptest.Server {
	t.Helper()
	useOwnSettings(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer op_right" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"detail":"authentication required"}`)
			return
		}
		_, _ = io.WriteString(w, workspaces)
	}))
	t.Cleanup(server.Close)
	return server
}

func pipeToStdin(t *testing.T, text string) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(write, text)
	_ = write.Close()
	before := os.Stdin
	os.Stdin = read
	t.Cleanup(func() { os.Stdin = before; _ = read.Close() })
}
