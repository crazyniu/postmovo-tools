package commands

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAQRCodeIsAPictureOthersCanOpen(t *testing.T) {
	server := newCommandServer(t, map[string]string{"GET /workspaces/ws-1/links/link-1/qr": `{"data_url":"data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString([]byte("<svg/>")) + `"}`})
	path := filepath.Join(t.TempDir(), "code.svg")
	server.mustRefuse(t, "--output", "link", "qr", "link-1")
	server.mustRun(t, "link", "qr", "link-1", "--format", "svg", "-o", path)
	picture, err := os.ReadFile(path)
	if err != nil || string(picture) != "<svg/>" {
		t.Errorf("picture = %q, %v", picture, err)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o044 != 0o044 {
		t.Errorf("rights = %v, %v", info.Mode(), err)
	}
}

func TestChangingALinkKeepsTheRest(t *testing.T) {
	server := newCommandServer(t, map[string]string{
		"GET /workspaces/ws-1/links/report":   `{"links":[{"id":"link-1","revision":3,"destination":"https://example.org","title":"Sale","campaign":"spring","tags":["a"],"status":"active","targets":[{"url":"https://example.org/b","weight":2}]}]}`,
		"PATCH /workspaces/ws-1/links/link-1": `{"id":"link-1"}`,
	})
	server.mustRun(t, "link", "update", "link-1", "--title", "Big sale", "--target", "3=https://example.org/?a=b")
	body := server.writes[0].body
	for field, want := range map[string]any{"revision": 3.0, "destination": "https://example.org", "title": "Big sale", "campaign": "spring"} {
		if body[field] != want {
			t.Errorf("%s = %v, want %v", field, body[field], want)
		}
	}
	target := body["targets"].([]any)[0].(map[string]any)
	if target["url"] != "https://example.org/?a=b" || target["weight"] != 3.0 {
		t.Errorf("target = %v", target)
	}
}
