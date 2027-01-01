package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheKeyIsSentToNobodyElse(t *testing.T) {
	stranger := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("another server got %s with the key %q", r.URL, r.Header.Get("Authorization"))
	}))
	defer stranger.Close()
	server := httptest.NewServer(http.RedirectHandler(stranger.URL+"/api/v1/workspaces", http.StatusTemporaryRedirect))
	defer server.Close()
	_, err := New(server.URL, "op_test").Workspaces(t.Context())
	if err == nil || !strings.Contains(err.Error(), stranger.URL) {
		t.Errorf("a redirect must be named: %v", err)
	}
}

func TestAddressesThatWouldShowTheKeyAreRefused(t *testing.T) {
	for address, good := range map[string]bool{
		"https://app.example.org/": true, "http://localhost:8080": true, "http://127.0.0.5": true, "http://[::1]:80": true,
		"http://app.example.org": false, "app.example.org": false, "https://user:word@app.example.org": false, "http://localhost.example.org": false, "ftp://app.example.org": false, "": false,
	} {
		if checked, err := CheckAddress(address); (err == nil) != good || strings.HasSuffix(checked, "/") {
			t.Errorf("%q = %q, %v", address, checked, err)
		}
		if good {
			continue
		}
		if err := New(address, "op_test").Healthy(t.Context()); err == nil || Interrupted(err) {
			t.Errorf("%q was asked: %v", address, err)
		}
	}
}

func TestThePageOfAProxyDoesNotFillTheScreen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<html>\n<h1>502 é</h1>\n"+strings.Repeat("<p>Please wait.</p>\n", 500))
	}))
	defer server.Close()
	err := New(server.URL, "").Healthy(t.Context())
	if err == nil || !strings.HasPrefix(err.Error(), "HTTP 502: <html> <h1>502 é</h1>") || len(err.Error()) > 400 || strings.Contains(err.Error(), "\n") {
		t.Errorf("err = %v", err)
	}
}
