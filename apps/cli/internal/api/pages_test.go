package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"
)

// listServer pages through items the way the named list of the API does.
func listServer(t *testing.T, answer func(w http.ResponseWriter, query url.Values, request int)) (*Client, *int) {
	t.Helper()
	requests := new(int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests++
		if *requests > 20 {
			t.Error("the list is read forever")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		answer(w, r.URL.Query(), *requests)
	}))
	t.Cleanup(server.Close)
	return New(server.URL, "t"), requests
}

func TestAllPagesAreReadInEveryStyleOfTheAPI(t *testing.T) {
	pages := map[string]string{"": `{"id":"1"},{"id":"2"}`, "c2": `{"id":"2"},{"id":"3"}`, "c3": `{"id":"4"}`}
	next := map[string]string{"": "c2", "c2": "c3"}
	byOffset := map[string]string{"": `{"id":"1"},{"id":"2"}`, "0": `{"id":"1"},{"id":"2"}`, "2": `{"id":"3"},{"id":"4"}`}
	moved := map[string]string{"": `{"id":"1"},{"id":"2"}`, "2": `{"id":"1"},{"id":"2"}`, "4": `{"id":"3"},{"id":"4"}`}
	for _, test := range []struct {
		name, path, want string
		requests         int
		answer           func(w http.ResponseWriter, query url.Values, request int)
	}{
		{"cursor in a header", "/list?offset=0", `[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}]`, 3, func(w http.ResponseWriter, query url.Values, _ int) {
			cursor := query.Get("cursor")
			if cursor != "" && query.Has("offset") {
				t.Error("a cursor and an offset were sent together")
			}
			w.Header().Set("X-Next-Cursor", next[cursor])
			_, _ = fmt.Fprintf(w, "[%s]", pages[cursor])
		}},
		{"cursor in the body", "/list", `{"has_more":false,"items":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}],"sync":[7]}`, 3, func(w http.ResponseWriter, query url.Values, _ int) {
			cursor := query.Get("cursor")
			_, _ = fmt.Fprintf(w, `{"items":[%s],"next_cursor":%q,"has_more":true,"sync":[7]}`, pages[cursor], next[cursor])
		}},
		{"workspace log entries", "/workspaces/ws-1/logs", `{"entries":[{"kind":"webhook","id":"1"},{"kind":"tool","id":"1"},{"kind":"publishing","id":"2"}]}`, 2, func(w http.ResponseWriter, query url.Values, _ int) {
			if query.Get("cursor") == "" {
				_, _ = w.Write([]byte(`{"entries":[{"kind":"webhook","id":"1"}],"next_cursor":"c2"}`))
				return
			}
			_, _ = w.Write([]byte(`{"entries":[{"kind":"webhook","id":"1"},{"kind":"tool","id":"1"},{"kind":"publishing","id":"2"}]}`))
		}},
		{"both lists of the analytics", "/list", `{"content":["a","a","b","c"],"publications":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}],"summary":1}`, 5, func(w http.ResponseWriter, query url.Values, _ int) {
			cursor := query.Get("cursor")
			content := map[string]string{"": `"content":["a","a"],"content_next_cursor":"d2"`, "d2": `"content":["b"],"content_next_cursor":"d3"`, "d3": `"content":["c"]`}[cursor]
			if content == "" {
				content = `"content":[]`
			}
			_, _ = fmt.Fprintf(w, `{%s,"publications":[%s],"publication_next_cursor":%q,"summary":1}`, content, pages[cursor], next[cursor])
		}},
		{"offset in a header", "/publications?calendar_from=a", `[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}]`, 2, func(w http.ResponseWriter, query url.Values, _ int) {
			w.Header().Set("X-Has-More", strconv.FormatBool(query.Get("offset") == ""))
			w.Header().Set("X-Next-Offset", map[string]string{"": "2", "2": "4"}[query.Get("offset")])
			_, _ = fmt.Fprintf(w, "[%s]", byOffset[query.Get("offset")])
		}},
		{"offset with a total", "/list", `{"media":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}],"total":4}`, 2, func(w http.ResponseWriter, query url.Values, _ int) {
			_, _ = fmt.Fprintf(w, `{"media":[%s],"total":4}`, byOffset[query.Get("offset")])
		}},
		{"offset with a total and a page that only repeats", "/list", `{"media":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}],"total":6}`, 3, func(w http.ResponseWriter, query url.Values, _ int) {
			_, _ = fmt.Fprintf(w, `{"media":[%s],"total":6}`, moved[query.Get("offset")])
		}},
		{"offset with a total that is never reached", "/list", `{"media":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}],"total":9}`, 3, func(w http.ResponseWriter, query url.Values, _ int) {
			_, _ = fmt.Fprintf(w, `{"media":[%s],"total":9}`, byOffset[query.Get("offset")])
		}},
		{"offset without a total", "/list?offset=0", `{"items":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}]}`, 3, func(w http.ResponseWriter, query url.Values, _ int) {
			_, _ = fmt.Fprintf(w, `{"items":[%s]}`, byOffset[query.Get("offset")])
		}},
		{"one short page", "/list", `{"options":[{"id":"1"}]}`, 1, func(w http.ResponseWriter, _ url.Values, _ int) {
			_, _ = w.Write([]byte(`{"options":[{"id":"1"}]}`))
		}},
		{"not a list", "/one", `{"id":"1"}`, 1, func(w http.ResponseWriter, _ url.Values, _ int) {
			_, _ = w.Write([]byte(`{"id":"1"}`))
		}},
		{"empty list", "/list", `[]`, 1, func(w http.ResponseWriter, _ url.Values, _ int) { _, _ = w.Write([]byte(`null`)) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, requests := listServer(t, test.answer)
			var got json.RawMessage
			if err := client.send(WithAllPages(t.Context()), http.MethodGet, test.path, nil, &got); err != nil {
				t.Fatal(err)
			}
			if string(got) != test.want || *requests != test.requests {
				t.Errorf("read %s with %d requests, want %s with %d", got, *requests, test.want, test.requests)
			}
		})
	}
}

func TestALongListSurvivesTheRequestLimitAndABrokenPage(t *testing.T) {
	pageRetryDelay = time.Millisecond
	t.Cleanup(func() { pageRetryDelay = time.Second })
	client, requests := listServer(t, func(w http.ResponseWriter, query url.Values, request int) {
		switch request {
		case 2:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		case 3:
			w.WriteHeader(http.StatusBadGateway)
		default:
			page, _ := strconv.Atoi(query.Get("cursor"))
			if page < 2 {
				w.Header().Set("X-Next-Cursor", strconv.Itoa(page+1))
			}
			_, _ = fmt.Fprintf(w, `[%d]`, page)
		}
	})
	var got []int
	if err := client.send(WithAllPages(t.Context()), http.MethodGet, "/list", nil, &got); err != nil || fmt.Sprint(got) != "[0 1 2]" || *requests != 5 {
		t.Errorf("read %v with %d requests: %v", got, *requests, err)
	}

	for _, refusal := range []struct {
		status int
		after  string
	}{{http.StatusTooManyRequests, "900"}, {http.StatusForbidden, ""}} {
		client, requests = listServer(t, func(w http.ResponseWriter, _ url.Values, _ int) {
			w.Header().Set("Retry-After", refusal.after)
			w.WriteHeader(refusal.status)
		})
		var answer *Error
		if err := client.send(WithAllPages(t.Context()), http.MethodGet, "/list", nil, &got); !errors.As(err, &answer) || answer.StatusCode != refusal.status || *requests != 1 {
			t.Errorf("status %d: %v after %d requests", refusal.status, err, *requests)
		}
	}
}

func TestARepeatedCursorStopsTheList(t *testing.T) {
	for name, next := range map[string]map[string]string{
		"the same page": {"": "a", "a": "a"},
		"a longer ring": {"": "a", "a": "b", "b": "c", "c": "a"},
	} {
		for _, inHeader := range []bool{false, true} {
			client, requests := listServer(t, func(w http.ResponseWriter, query url.Values, request int) {
				cursor := next[query.Get("cursor")]
				if inHeader {
					w.Header().Set("X-Next-Cursor", cursor)
					_, _ = fmt.Fprintf(w, `[%d]`, request)
					return
				}
				_, _ = fmt.Fprintf(w, `{"items":[%d],"next_cursor":%q}`, request, cursor)
			})
			if err := client.send(WithAllPages(t.Context()), http.MethodGet, "/list", nil, new(json.RawMessage)); err == nil || *requests != len(next) {
				t.Errorf("%s, header %v: %v after %d requests", name, inHeader, err, *requests)
			}
		}
	}
}

func TestAWrongLaterPageIsNotTheEndOfTheList(t *testing.T) {
	for name, page := range map[string]string{
		"no items":         `{"ok":true}`,
		"items of no list": `{"items":{"id":"2"}}`,
		"another list":     `{"links":[{"id":"2"}]}`,
		"a bare list":      `[{"id":"2"}]`,
		"null":             `null`,
		"a numeric cursor": `{"items":[{"id":"2"}],"next_cursor":3}`,
	} {
		client, _ := listServer(t, func(w http.ResponseWriter, query url.Values, _ int) {
			if query.Get("cursor") == "" {
				_, _ = w.Write([]byte(`{"items":[{"id":"1"}],"next_cursor":"c2"}`))
				return
			}
			_, _ = w.Write([]byte(page))
		})
		var got json.RawMessage
		if err := client.send(WithAllPages(t.Context()), http.MethodGet, "/list", nil, &got); err == nil {
			t.Errorf("%s: read %s", name, got)
		}
	}
}
