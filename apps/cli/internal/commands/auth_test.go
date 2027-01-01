package commands

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/zalando/go-keyring"
)

func TestSignInTakesAKeyPipedByWindowsPowerShell(t *testing.T) {
	srv := signInServer(t, oneWorkspace)
	pipeToStdin(t, "\ufeffop_right\r\n")
	out, err := runForOutput(t, "--instance", srv.URL, "auth", "login", "--with-token")
	if err != nil {
		t.Fatalf("sign-in failed: %v", err)
	}
	if stored, _ := keyring.Get("postmovo-cli", "profile:default"); stored != "op_right" {
		t.Fatalf("stored key = %q", stored)
	}
	if !strings.Contains(out, `Using workspace "My workspace".`) {
		t.Fatalf("the only workspace was not chosen: %s", out)
	}
}

func TestSignInRefusesAKeyTheServerDoesNotKnow(t *testing.T) {
	srv := signInServer(t, oneWorkspace)
	pipeToStdin(t, "op_wrong\n")
	out, err := runForOutput(t, "--instance", srv.URL, "auth", "login", "--with-token")
	if err == nil || !strings.Contains(err.Error(), "does not accept this key") {
		t.Fatalf("a wrong key was accepted: %v %s", err, out)
	}
	if stored, _ := keyring.Get("postmovo-cli", "profile:default"); stored != "" {
		t.Fatalf("the wrong key was stored: %q", stored)
	}
}

// The guides for the bridge sign in with a profile of their own.
func TestSignInCreatesANamedProfile(t *testing.T) {
	srv := signInServer(t, `[{"id":"ws-1","name":"One"},{"id":"ws-2","name":"Two"}]`)
	pipeToStdin(t, "op_right\n")
	out, err := runForOutput(t, "--instance", srv.URL, "--profile", "postmovo", "auth", "login", "--with-token")
	if err != nil {
		t.Fatalf("sign-in failed: %v", err)
	}
	if !strings.Contains(out, "postmovo workspace use") {
		t.Fatalf("nothing says how to choose between two workspaces: %s", out)
	}
	config, err := os.ReadFile(filepath.Join(os.Getenv("POSTMOVO_CONFIG_DIR"), "config.toml"))
	if err != nil || !strings.Contains(string(config), "[profiles.postmovo]") {
		t.Fatalf("the profile was not saved: %v %s", err, config)
	}
	if _, err := runForOutput(t, "--instance", srv.URL, "--profile", "unknown", "workspace", "list"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("a misspelled profile must still be refused: %v", err)
	}
}

func TestTextFromWindowsProgramsIsReadAsUTF8(t *testing.T) {
	want := "Grüße, 你好 🎉"
	units := append([]uint16{0xFEFF}, utf16.Encode([]rune(want))...)
	little, big := make([]byte, 2*len(units)), make([]byte, 2*len(units))
	for index, unit := range units {
		binary.LittleEndian.PutUint16(little[2*index:], unit)
		binary.BigEndian.PutUint16(big[2*index:], unit)
	}
	for name, data := range map[string][]byte{"UTF-8": []byte(want), "marked UTF-8": []byte("\ufeff" + want), "UTF-16 LE": little, "UTF-16 BE": big} {
		if got := string(plainText(data)); got != want {
			t.Errorf("%s = %q", name, got)
		}
	}
}

// browserServer hands out a key after these answers to the question for it.
func browserServer(t *testing.T, answers ...string) *httptest.Server {
	t.Helper()
	useOwnSettings(t)
	pollUnit = time.Millisecond
	t.Cleanup(func() { pollUnit = time.Second })
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/cli/auth/start":
			_, _ = io.WriteString(w, `{"verification_url":"https://app.example.org/device","user_code":"ABCD-1234","device_code":"device-1","interval":1,"expires_in":5000}`)
		case "/api/v1/cli/auth/poll":
			answer := answers[min(asked, len(answers)-1)]
			asked++
			if status, err := strconv.Atoi(answer); err == nil {
				w.WriteHeader(status)
				return
			}
			_, _ = io.WriteString(w, answer)
		case "/api/v1/workspaces":
			_, _ = io.WriteString(w, oneWorkspace)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestSignInWithTheBrowserSurvivesLostAnswers(t *testing.T) {
	server := browserServer(t, "502", `{"status":"authorization_pending"}`, "429", `{"status":"approved","token":"op_right","expires_at":"2030-01-01T10:00:00Z"}`)
	opened := ""
	openBrowser = func(address string) error { opened = address; return errors.New("no browser here") }
	t.Cleanup(func() { openBrowser = startBrowser })
	out, messages, err := executeRoot(t, "--instance", server.URL, "--json", "auth", "login")
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	if err := json.Unmarshal([]byte(out), &result); err != nil || result["workspace"] != "My workspace" || result["expires_at"] != "2030-01-01T10:00:00Z" {
		t.Errorf("standard output is no clean JSON: %v\n%s", err, out)
	}
	mustContain(t, messages, "https://app.example.org/device", "ABCD-1234")
	if opened != "https://app.example.org/device" {
		t.Errorf("opened %q", opened)
	}
}

func TestSignInEndsWhenThePersonRefuses(t *testing.T) {
	server := browserServer(t, `{"status":"access_denied"}`)
	openBrowser = func(address string) error { t.Errorf("--device opened %s", address); return nil }
	t.Cleanup(func() { openBrowser = startBrowser })
	if _, err := runForOutput(t, "--instance", server.URL, "auth", "login", "--device"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("err = %v", err)
	}
}

func TestSignInWithoutAKeyringNamesTheOtherWay(t *testing.T) {
	server := signInServer(t, oneWorkspace)
	keyring.MockInitWithError(errors.New("no keyring here"))
	pipeToStdin(t, "op_right\n")
	if _, err := runForOutput(t, "--instance", server.URL, "auth", "login", "--with-token"); err == nil || !strings.Contains(err.Error(), "--insecure-storage") {
		t.Fatalf("err = %v", err)
	}
	pipeToStdin(t, "op_right\n")
	if _, err := runForOutput(t, "--instance", server.URL, "auth", "login", "--with-token", "--insecure-storage"); err != nil {
		t.Fatal(err)
	}
	mustContain(t, mustRunRoot(t, "auth", "status"), "yes", "credentials.json")
	if out := mustRunRoot(t, "workspace", "list"); !strings.Contains(out, "My workspace") {
		t.Errorf("the stored key does not work: %s", out)
	}
}

func mustRunRoot(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runForOutput(t, args...)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out
}

// signedIn makes a profile with a key and a workspace.
func signedIn(t *testing.T, profile string) string {
	t.Helper()
	server := signInServer(t, oneWorkspace)
	pipeToStdin(t, "op_right\n")
	mustRunRoot(t, "--instance", server.URL, "--profile", profile, "auth", "login", "--with-token")
	return server.URL
}

func TestAKeyDoesNotFollowAProfileToAnotherServer(t *testing.T) {
	address := signedIn(t, "work")
	if out := mustRunRoot(t, "instance", "add", "work", address+"/"); strings.Contains(out, "auth login") {
		t.Errorf("the same server signed the profile out: %s", out)
	}
	mustContain(t, mustRunRoot(t, "doctor"), "My workspace")
	mustContain(t, mustRunRoot(t, "instance", "add", "work", "https://other.example"), "postmovo auth login --profile work")
	if key, _ := keyring.Get("postmovo-cli", "profile:work"); key != "" {
		t.Errorf("the old key stays: %s", key)
	}
	if settings, _ := os.ReadFile(filepath.Join(os.Getenv("POSTMOVO_CONFIG_DIR"), "config.toml")); strings.Contains(string(settings), "ws-1") {
		t.Errorf("the old workspace stays:\n%s", settings)
	}
}

func TestAStoredKeyIsNotSentToAServerNamedForOneCommand(t *testing.T) {
	address := signedIn(t, "work")
	asked := 0
	stranger := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		t.Errorf("another server was asked with %q", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer stranger.Close()
	if _, err := runForOutput(t, "--instance", stranger.URL, "workspace", "list"); err == nil || !strings.Contains(err.Error(), address) {
		t.Errorf("err = %v, want the server of the key", err)
	}
	var messages bytes.Buffer
	if code := runMCP(t.Context(), "test", []string{"--instance", stranger.URL}, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), io.Discard, &messages); code != 1 {
		t.Errorf("the bridge ended with %d: %s", code, messages.String())
	}
	if out := mustRunRoot(t, "--instance", stranger.URL, "--json", "auth", "status"); !strings.Contains(out, `"token": false`) {
		t.Errorf("status = %s", out)
	}
	mustContain(t, mustRunRoot(t, "--instance", address+"/", "workspace", "list"), "My workspace")
	if _, err := runForOutput(t, "--instance", stranger.URL, "--token", "theirs", "post", "list"); !errors.Is(err, errNoWorkspace) {
		t.Errorf("err = %v, want that the workspace of the profile means nothing there", err)
	}
	if asked > 0 {
		t.Errorf("%d requests", asked)
	}
}

func TestARemovedProfileLeavesNoKey(t *testing.T) {
	signedIn(t, "work")
	mustRunRoot(t, "instance", "remove", "work")
	if key, _ := keyring.Get("postmovo-cli", "profile:work"); key != "" {
		t.Errorf("the key stays: %s", key)
	}
	var list struct {
		CurrentProfile string
		Profiles       map[string]any
	}
	if err := json.Unmarshal([]byte(mustRunRoot(t, "--json", "instance", "list")), &list); err != nil || list.CurrentProfile != "" || len(list.Profiles) != 0 {
		t.Errorf("profiles = %+v, %v", list, err)
	}
}

func TestTwoWorkspacesWithOneNameAreNotGuessed(t *testing.T) {
	server := signInServer(t, `[{"id":"ws-1","name":"Studio"},{"id":"ws-2","name":"Studio"},{"id":"ws-3","name":"studio 2"}]`)
	use := func(name string) (string, error) {
		return runForOutput(t, "--instance", server.URL, "--token", "op_right", "workspace", "use", name)
	}
	if _, err := use("Studio"); err == nil || !strings.Contains(err.Error(), "ws-1, ws-2") {
		t.Errorf("err = %v", err)
	}
	for _, name := range []string{"ws-2", "Studio 2"} {
		if _, err := use(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
