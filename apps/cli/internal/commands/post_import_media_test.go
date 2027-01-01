package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestImportChecksEveryExistingMediaIDBeforeWriting(t *testing.T) {
	server := newCommandServer(t, map[string]string{
		"GET /media":         `{"media":[{"id":"known"}],"total":1}`,
		"POST /publications": `{"id":"post-1","revision":1}`,
	})
	file := filepath.Join(t.TempDir(), "posts.csv")
	if err := os.WriteFile(file, []byte("text,media\nFirst,known\nSecond,missing-id\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false} {
		server.reads, server.writes = nil, nil
		args := []string{"--yes", "post", "import", file}
		if dry {
			args = append(args, "--dry-run")
		}
		output, err := server.run(t, args...)
		if err == nil || len(server.writes) != 0 {
			t.Errorf("dry-run=%t: err=%v writes=%d output=%s", dry, err, len(server.writes), output)
		}
		var lookups int
		for _, request := range server.reads {
			if request.path == "/media" {
				lookups++
				if len(request.query["media_id"]) != 0 {
					t.Errorf("multiple IDs narrowed to one: %v", request.query)
				}
			}
		}
		if lookups != 1 {
			t.Errorf("checked the same page %d times, want one", lookups)
		}
		if !strings.Contains(output, "missing-id") {
			t.Errorf("missing media not identified: %s", output)
		}
	}
}

func TestCLIResolvesMediaIDBeyondNewestPage(t *testing.T) {
	t.Run("exact lookup", func(t *testing.T) {
		checkCLIMediaLookup(t, true, []string{"0"})
	})
	t.Run("server ignores the filter", func(t *testing.T) {
		checkCLIMediaLookup(t, false, []string{"0", "200"})
	})
}

func checkCLIMediaLookup(t *testing.T, byID bool, want []string) {
	t.Helper()
	var offsets []string
	var writes int
	first := make([]map[string]string, 200)
	for i := range first {
		first[i] = map[string]string{"id": fmt.Sprintf("recent-%d", i)}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		route := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1")
		switch route {
		case "GET /workspaces":
			_, _ = w.Write([]byte(`[{"id":"ws-1","name":"Production"}]`))
		case "GET /workspaces/ws-1/settings":
			_, _ = w.Write([]byte(`{"timezone":"UTC"}`))
		case "GET /accounts":
			_, _ = w.Write([]byte("[]"))
		case "GET /media":
			q := r.URL.Query()
			if q.Get("workspace_id") != "ws-1" {
				t.Error("wrong workspace")
			}
			if q.Has("lifecycle") || q.Has("asset_kind") {
				t.Errorf("looked outside the library: %s", r.URL.RawQuery)
			}
			offset := q.Get("offset")
			offsets = append(offsets, offset)
			if byID && q.Get("media_id") == "old-media" {
				_, _ = w.Write([]byte(`{"media":[{"id":"old-media"}],"total":1}`))
				return
			}
			page := first
			if offset == "200" {
				page = []map[string]string{{"id": "old-media"}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"media": page, "total": 201})
		case "POST /publications":
			writes++
			var body struct {
				Media []struct {
					MediaID string `json:"media_id"`
				} `json:"media"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body.Media) != 1 || body.Media[0].MediaID != "old-media" {
				t.Errorf("media = %+v", body.Media)
			}
			_, _ = w.Write([]byte(`{"id":"post-1","revision":1}`))
		default:
			t.Errorf("unexpected request %s", route)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base := []string{"--instance", server.URL, "--token", "op_cli_test", "--workspace", "Production", "--yes"}
	file := filepath.Join(t.TempDir(), "posts.csv")
	if err := os.WriteFile(file, []byte("text,media\nWith image,old-media\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"post", "create", "--content", "With image", "--media", "old-media"}, {"post", "import", file}} {
		writes = 0
		offsets = nil
		if _, err := runForOutput(t, append(append([]string{}, base...), args...)...); err != nil || writes != 1 || !slices.Equal(offsets, want) {
			t.Errorf("args=%v err=%v writes=%d offsets=%v, want %v", args, err, writes, offsets, want)
		}
	}
}

func TestImportFromStdinNeedsTheYesAsAFlag(t *testing.T) {
	server := newCommandServer(t, map[string]string{"POST /publications": `{"id":"post-1","revision":1}`})
	input := func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "posts.csv")
		if err := os.WriteFile(file, []byte("text\nFirst\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		posts, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		before := os.Stdin
		os.Stdin = posts
		t.Cleanup(func() { os.Stdin = before; _ = posts.Close() })
	}
	t.Run("without", func(t *testing.T) {
		input(t)
		output, err := server.run(t, "post", "import", "-")
		if err == nil || !strings.Contains(err.Error(), "--yes") || !strings.Contains(err.Error(), "--dry-run") || output != "" {
			t.Fatalf("err = %v, output = %q", err, output)
		}
		if len(server.writes) != 0 {
			t.Fatalf("writes = %v", server.writes)
		}
	})
	t.Run("with", func(t *testing.T) {
		input(t)
		if _, err := server.run(t, "--yes", "post", "import", "-"); err != nil || len(server.writes) != 1 {
			t.Fatalf("err = %v, writes = %v", err, server.writes)
		}
	})
}
