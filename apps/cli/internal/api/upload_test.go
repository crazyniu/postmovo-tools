package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// library is a server that takes files, and the storage it sends them to.
type library struct {
	*httptest.Server
	storage *httptest.Server
	lock    sync.Mutex

	session   string // the plan, with STORAGE for the address of the storage
	completed []int  // status of each answer to complete; the last one stays
	stored    func(w http.ResponseWriter, r *http.Request, body string) bool

	parts    map[string]string
	requests []string
}

func newLibrary(t *testing.T, session string) *library {
	t.Helper()
	partRetryDelay, checkDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { partRetryDelay, checkDelay = 500*time.Millisecond, 2*time.Second })
	l := &library{session: session, completed: []int{200}, parts: map[string]string{}}
	l.storage = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if key := r.Header.Get("Authorization"); key != "" {
			t.Errorf("the storage got the key %q", key)
		}
		if l.stored != nil && !l.stored(w, r, string(body)) {
			return
		}
		l.lock.Lock()
		defer l.lock.Unlock()
		l.parts[r.URL.Path] = string(body)
	}))
	t.Cleanup(l.storage.Close)
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.lock.Lock()
		defer l.lock.Unlock()
		body, _ := io.ReadAll(r.Body)
		request := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1")
		l.requests = append(l.requests, request)
		if r.Header.Get("Authorization") != "Bearer op_test" {
			t.Errorf("%s came without the key", request)
		}
		switch request {
		case "POST /media/upload-session":
			_, _ = io.WriteString(w, strings.ReplaceAll(l.session, "STORAGE", l.storage.URL))
		case "POST /parts":
			var asked struct {
				Numbers []int `json:"part_numbers"`
			}
			_ = json.Unmarshal(body, &asked)
			var signed []string
			for _, number := range slices.Backward(asked.Numbers) {
				signed = append(signed, fmt.Sprintf(`{"part_number":%d,"method":"PUT","url":"%s/part/%d?signed=%d"}`, number, l.storage.URL, number, len(l.requests)))
			}
			_, _ = fmt.Fprintf(w, `{"parts":[%s]}`, strings.Join(signed, ","))
		case "POST /complete":
			status := l.completed[0]
			if len(l.completed) > 1 {
				l.completed = l.completed[1:]
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"id":"media-1","url":"/media/media-1"}`)
		case "GET /media":
			_, _ = io.WriteString(w, `{"media":[{"id":"media-1","alt_text":"A kite"}]}`)
		case "PUT /direct":
			l.parts["direct"] = string(body)
		case "PATCH /media/media-1", "POST /media/upload-session/media-1/abort":
			l.requests[len(l.requests)-1] += " " + string(body)
			_, _ = io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected request %s", request)
		}
	}))
	t.Cleanup(l.Close)
	return l
}

func (l *library) send(ctx context.Context, t *testing.T, text string) (Item[Media], error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "photo.png")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return New(l.URL, "op_test").UploadFile(ctx, "ws-1", path, "A kite")
}

func (l *library) count(request string) int {
	l.lock.Lock()
	defer l.lock.Unlock()
	found := 0
	for _, made := range l.requests {
		if strings.HasPrefix(made, request) {
			found++
		}
	}
	return found
}

const (
	wholeFile = `{"media_id":"media-1","complete_url":"/api/v1/complete","upload":{"mode":"single","method":"PUT","url":"STORAGE/file","headers":{"Content-Type":"image/png","Host":"wrong.example","Content-Length":"1"}}}`
	fiveParts = `{"media_id":"media-1","complete_url":"/api/v1/complete","upload":{"mode":"multipart","multipart":{"part_size":4,"part_count":5,"parts_url":"/api/v1/parts","max_parts_per_request":2}}}`
	eighteen  = "aaaabbbbccccddddee"
)

func TestTheStorageGetsTheFileWithoutTheKey(t *testing.T) {
	l := newLibrary(t, wholeFile)
	l.stored = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		if r.Header.Get("Content-Type") != "image/png" || r.Host == "wrong.example" {
			t.Errorf("headers = %v, host %s", r.Header, r.Host)
		}
		return true
	}
	media, err := l.send(t.Context(), t, "a picture")
	if err != nil || media.View.ID != "media-1" || l.parts["/file"] != "a picture" {
		t.Errorf("media = %+v, %v; stored %v", media.View, err, l.parts)
	}
	l.session = strings.Replace(wholeFile, "STORAGE/file", "/api/v1/direct", 1)
	if _, err := l.send(t.Context(), t, "to the server"); err != nil || l.parts["direct"] != "to the server" {
		t.Errorf("sent to the server itself: %v, %v", l.parts, err)
	}
	l.session = strings.Replace(wholeFile, "STORAGE", "http://storage.example.org", 1)
	if _, err := l.send(t.Context(), t, "a picture"); err == nil || !strings.Contains(err.Error(), "not safe") {
		t.Errorf("an address without https was used: %v", err)
	}
}

func TestAFileTheLibraryHasGetsItsDescription(t *testing.T) {
	l := newLibrary(t, `{"media_id":"media-1","deduped":true}`)
	media, err := l.send(t.Context(), t, "a picture")
	if err != nil || media.View.AltText != "A kite" || l.count(`PATCH /media/media-1 {"alt_text":"A kite"}`) != 1 {
		t.Errorf("media = %+v, %v; requests %v", media.View, err, l.requests)
	}
}

func TestPartsArriveAfterFailuresThatPass(t *testing.T) {
	l := newLibrary(t, fiveParts)
	tried := map[string]int{}
	var lock sync.Mutex
	l.stored = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		lock.Lock()
		defer lock.Unlock()
		tried[r.URL.Path]++
		switch {
		case r.URL.Path == "/part/2" && tried[r.URL.Path] < 4:
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.URL.Path == "/part/3" && tried[r.URL.Path] == 1:
			w.WriteHeader(http.StatusForbidden)
			tried["signed "+r.URL.RawQuery]++
		case r.URL.Path == "/part/3" && tried["signed "+r.URL.RawQuery] > 0:
			t.Error("an address that has expired was used again")
		default:
			return true
		}
		return false
	}
	if _, err := l.send(t.Context(), t, eighteen); err != nil {
		t.Fatal(err)
	}
	for part, want := range map[string]string{"1": "aaaa", "2": "bbbb", "3": "cccc", "4": "dddd", "5": "ee"} {
		if got := l.parts["/part/"+part]; got != want {
			t.Errorf("part %s = %q, want %q", part, got, want)
		}
	}
	// Three batches of at most two addresses, and one new address.
	if l.count("POST /parts") != 4 || l.count("POST /media/upload-session/media-1/abort") != 0 {
		t.Errorf("requests = %v", l.requests)
	}
}

func TestAFileThatCannotBeSentIsTakenBack(t *testing.T) {
	refused := newLibrary(t, fiveParts)
	refused.stored = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		if r.URL.Path == "/part/2" {
			w.WriteHeader(http.StatusBadRequest)
		}
		return r.URL.Path != "/part/2"
	}
	if _, err := refused.send(t.Context(), t, eighteen); err == nil || !strings.Contains(err.Error(), "part 2 of 5: HTTP 400") {
		t.Errorf("err = %v", err)
	}
	canceled := newLibrary(t, fiveParts)
	ctx, cancel := context.WithCancel(t.Context())
	canceled.stored = func(http.ResponseWriter, *http.Request, string) bool { cancel(); return true }
	if _, err := canceled.send(ctx, t, eighteen); err == nil {
		t.Error("a canceled file was reported as sent")
	}
	whole := newLibrary(t, wholeFile)
	whole.stored = func(w http.ResponseWriter, _ *http.Request, _ string) bool {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	if _, err := whole.send(t.Context(), t, eighteen); err == nil {
		t.Error("a refused file was reported as sent")
	}
	for name, l := range map[string]*library{"refused": refused, "canceled": canceled, "whole": whole} {
		if l.count(`POST /media/upload-session/media-1/abort {"workspace_id":"ws-1"}`) != 1 || l.count("POST /complete") != 0 {
			t.Errorf("%s: requests = %v", name, l.requests)
		}
	}
}

func TestTheFileIsReadyOnlyWhenItWasChecked(t *testing.T) {
	for _, test := range []struct {
		name    string
		answers []int
		asked   int
		reason  string
	}{
		{"checked later, with lost answers between", []int{202, 502, 502, 502, 502, 202, 502, 200}, 8, ""},
		{"unknown five times in a row", []int{502}, 5, "HTTP 502"},
		{"refused", []int{202, 422}, 2, "HTTP 422"},
	} {
		t.Run(test.name, func(t *testing.T) {
			l := newLibrary(t, wholeFile)
			l.completed = test.answers
			_, err := l.send(t.Context(), t, "a picture")
			if asked := l.count("POST /complete"); asked != test.asked || (err == nil) != (test.reason == "") || err != nil && !strings.Contains(err.Error(), test.reason) {
				t.Errorf("asked %d times, err = %v", asked, err)
			}
		})
	}
}

func TestAFileNobodyWaitsForIsTakenBack(t *testing.T) {
	l := newLibrary(t, wholeFile)
	l.completed = []int{202}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := l.send(ctx, t, "a picture"); err == nil {
		t.Error("a file that is still checked was reported as ready")
	}
	if l.count("POST /complete") == 0 || l.count("POST /media/upload-session/media-1/abort") != 1 {
		t.Errorf("requests = %v", l.requests)
	}
}

func TestFilesThatCannotBeMeantAreNotSent(t *testing.T) {
	folder := t.TempDir()
	empty := filepath.Join(folder, "empty.png")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	client := New("http://127.0.0.1:1", "op_test") // nobody answers there
	for path, reason := range map[string]string{folder: "is a folder", empty: "is empty"} {
		if _, err := client.UploadFile(t.Context(), "ws-1", path, ""); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: %v", path, err)
		}
	}
}
