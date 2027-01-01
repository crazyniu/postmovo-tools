package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type allPagesContext struct{}

// WithAllPages makes a list read with this context follow every page. The
// result looks like one page that holds everything.
func WithAllPages(ctx context.Context) context.Context {
	return context.WithValue(ctx, allPagesContext{}, true)
}

func allPages(ctx context.Context) bool {
	all, _ := ctx.Value(allPagesContext{}).(bool)
	return all
}

const pageAttempts = 4

var pageRetryDelay = time.Second

// pageLists are the fields a list answer keeps its items in, with the field
// that names the next page.
var pageLists = []struct{ items, next string }{
	{"publications", "publication_next_cursor"}, {"items", "next_cursor"}, {"options", "next_cursor"}, {"entries", "next_cursor"}, {"media", ""}, {"links", ""},
}

// listPage is one answer of a list read.
type listPage struct {
	object map[string]json.RawMessage // nil when the answer is the list itself
	field  string                     // where the object keeps its items
	items  []json.RawMessage
	next   string
	offset string // where the list goes on when it has no cursor
	total  int    // -1 when the server does not say
}

func readListPage(raw json.RawMessage, header http.Header) (*listPage, error) {
	page := &listPage{total: -1}
	if json.Unmarshal(raw, &page.items) == nil {
		page.next = header.Get("X-Next-Cursor")
		if header.Get("X-Has-More") == "true" {
			page.offset = header.Get("X-Next-Offset")
		}
		return page, nil
	}
	if err := json.Unmarshal(raw, &page.object); err != nil {
		return nil, &interruptedResponse{fmt.Errorf("decode response: %w", err)}
	}
	for _, list := range pageLists {
		if data, exists := page.object[list.items]; !exists || json.Unmarshal(data, &page.items) != nil {
			continue
		}
		page.field = list.items
		if next, exists := page.object[list.next]; exists {
			if err := json.Unmarshal(next, &page.next); err != nil {
				return nil, fmt.Errorf("read the next page of this list: %w", err)
			}
		}
		_ = json.Unmarshal(page.object["total"], &page.total)
		break
	}
	return page, nil
}

// wholeList collects the pages of one list.
type wholeList struct {
	first        *listPage
	items        []json.RawMessage
	seen         map[string]bool
	destinations []json.RawMessage // the analytics page these as a list of their own, beside their posts
}

// addDestinations takes them from one page and names the next page of them.
func (l *wholeList) addDestinations(page *listPage) (next string) {
	var rows []json.RawMessage
	_ = json.Unmarshal(page.object["content"], &rows)
	l.destinations = append(l.destinations, rows...)
	_ = json.Unmarshal(page.object["content_next_cursor"], &next)
	return next
}

// add takes the items of one page and counts the new ones. A list may grow
// while it is read; what moved to a later page is one item.
func (l *wholeList) add(page *listPage) (int, error) {
	if l.first == nil {
		l.first = page
	} else if page.field != l.first.field || (page.object == nil) != (l.first.object == nil) {
		return 0, errors.New("the server answered a later page of this list without its items")
	}
	added := 0
	for _, item := range page.items {
		if key := pageItemKey(page.field, item); !l.seen[key] {
			l.seen[key] = true
			l.items = append(l.items, item)
			added++
		}
	}
	return added, nil
}

// decode reads the list like one page that holds everything.
func (l *wholeList) decode(out any) error {
	var merged any = l.items
	if object := l.first.object; object != nil {
		object[l.first.field], _ = json.Marshal(l.items)
		if len(l.destinations) > 0 {
			object["content"], _ = json.Marshal(l.destinations)
		}
		delete(object, "content_next_cursor")
		delete(object, "next_cursor")
		delete(object, "publication_next_cursor")
		if _, exists := object["has_more"]; exists {
			object["has_more"] = json.RawMessage("false")
		}
		merged = object
	}
	data, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func (c *Client) getAllPages(ctx context.Context, path string, out any) error {
	address, err := url.Parse(path)
	if err != nil {
		return fmt.Errorf("invalid path %s: %w", path, err)
	}
	query := address.Query()
	offset, _ := strconv.Atoi(query.Get("offset"))
	// Feed items use a fixed-size offset page without a total or cursor. The
	// generic API command may omit offset, whose server default is zero.
	offsetWithoutTotal := query.Has("offset") || address.Path == "/api/v1/feeds/items"
	list := &wholeList{items: []json.RawMessage{}, seen: map[string]bool{}}
	cursors := map[string]bool{query.Get("cursor"): true}
	moreDestinations := ""
	for {
		address.RawQuery = query.Encode()
		var raw json.RawMessage
		meta, err := c.getPage(ctx, address.String(), &raw)
		if err != nil {
			return err
		}
		page, err := readListPage(raw, meta.Header)
		if err != nil {
			return err
		}
		if list.first == nil && page.object != nil && page.field == "" {
			return json.Unmarshal(raw, out) // not a list
		}
		added, err := list.add(page)
		if err != nil {
			return err
		}
		if next := list.addDestinations(page); next != "" {
			moreDestinations = next
		}
		if page.next == "" {
			page.next, moreDestinations = moreDestinations, ""
		}
		if page.next != "" {
			if cursors[page.next] {
				return errors.New("the server repeated a page of this list")
			}
			cursors[page.next] = true
			query.Set("cursor", page.next)
			query.Del("offset")
			continue
		}
		if page.offset != "" {
			next, err := strconv.Atoi(page.offset)
			if err != nil || next <= offset {
				return errors.New("the server repeated a page of this list")
			}
			offset = next
			query.Set("offset", page.offset)
			continue
		}
		offset += len(page.items)
		if query.Get("cursor") != "" || !moreByOffset(page, offset, added, offsetWithoutTotal) {
			return list.decode(out)
		}
		query.Set("offset", strconv.Itoa(offset))
	}
}

// moreByOffset says whether a list without a cursor goes on at this offset. A
// page may repeat what moved while the list was read, so a known total decides.
// Without one, a page that brings nothing new is the end.
func moreByOffset(page *listPage, offset, added int, withoutTotal bool) bool {
	if page.total < 0 {
		return withoutTotal && added > 0
	}
	return len(page.items) > 0 && offset < page.total
}

// getPage reads one page. A long list must not fail as a whole because the
// request limit or the connection stopped one of its pages.
func (c *Client) getPage(ctx context.Context, path string, raw *json.RawMessage) (*answerFacts, error) {
	for attempt := 1; ; attempt++ {
		meta, err := c.sendOnce(ctx, http.MethodGet, path, nil, raw)
		if err == nil || attempt == pageAttempts {
			return meta, err
		}
		wait := time.Duration(attempt) * pageRetryDelay
		var answer *Error
		if errors.As(err, &answer) && answer.StatusCode == http.StatusTooManyRequests {
			if answer.RetryAfter > time.Minute {
				return nil, err
			}
			wait = max(wait, answer.RetryAfter)
		} else if !Interrupted(err) {
			return nil, err
		}
		if !pause(ctx, wait) {
			return nil, err
		}
	}
}

func pageItemKey(field string, item json.RawMessage) string {
	var named struct {
		ID            string `json:"id"`
		Kind          string `json:"kind"`
		PublicationID string `json:"publication_id"`
	}
	if json.Unmarshal(item, &named) == nil {
		if named.ID != "" {
			// The ID of a log entry is unique within its kind.
			if field == "entries" {
				return named.Kind + " " + named.ID
			}
			return named.ID
		}
		if named.PublicationID != "" {
			return named.PublicationID
		}
	}
	return string(item)
}
