package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// Item is one entry of a list: as the server sent it, and the fields a table
// needs. It prints as JSON unchanged.
type Item[T any] struct {
	View T
	raw  json.RawMessage
}

// UnmarshalJSON keeps the entry and reads its view.
func (i *Item[T]) UnmarshalJSON(data []byte) error {
	i.raw = slices.Clone(data)
	return json.Unmarshal(data, &i.View)
}

// MarshalJSON returns the entry of the server.
func (i Item[T]) MarshalJSON() ([]byte, error) { return i.raw, nil }

// SocialAccount is a connected channel.
type SocialAccount struct {
	ID             string `json:"id"`
	Slug           string `json:"slug"`
	Platform       string `json:"platform"`
	Username       string `json:"account_username"`
	Alias          string `json:"alias"`
	InstanceURL    string `json:"instance_url"`
	IsActive       bool   `json:"is_active"`
	NeedsReconnect bool   `json:"needs_reconnect"`
}

// Channels reads the channels of a workspace.
func (c *Client) Channels(ctx context.Context, workspaceID string) ([]SocialAccount, error) {
	_, accounts, err := Call[[]SocialAccount](ctx, c, http.MethodGet, "/accounts", url.Values{"workspace_id": {workspaceID}}, nil)
	if err != nil {
		return nil, err
	}
	return *accounts, nil
}

// Workspace is one place a key opens.
type Workspace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// Workspaces reads the workspaces the key opens.
func (c *Client) Workspaces(ctx context.Context) ([]Item[Workspace], error) {
	_, workspaces, err := Call[[]Item[Workspace]](ctx, c, http.MethodGet, "/workspaces", nil, nil)
	if err != nil {
		return nil, err
	}
	return *workspaces, nil
}

// Token describes an API key without the key itself.
type Token struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Prefix     string `json:"token_prefix"`
	Scope      string `json:"scope"`
	LastUsedAt string `json:"last_used_at"`
	ExpiresAt  string `json:"expires_at"`
	RevokedAt  string `json:"revoked_at"`
}

// Publication is a post with the versions of its channels.
type Publication struct {
	ID          string      `json:"id"`
	WorkspaceID string      `json:"workspace_id"`
	Status      string      `json:"status"`
	Title       string      `json:"title"`
	SourceText  string      `json:"source_text"`
	Profile     string      `json:"content_profile"`
	ScheduledAt string      `json:"scheduled_at"`
	Revision    int         `json:"revision"`
	Media       []MediaFile `json:"media"`
	Segments    []Segment   `json:"segments"`
	Renditions  []Rendition `json:"renditions"`

	raw json.RawMessage
}

// UnmarshalJSON keeps the whole answer beside the fields.
func (p *Publication) UnmarshalJSON(data []byte) error {
	type fields Publication
	if err := json.Unmarshal(data, (*fields)(p)); err != nil {
		return err
	}
	p.raw = slices.Clone(data)
	return nil
}

// MarshalJSON returns the answer of the server.
func (p *Publication) MarshalJSON() ([]byte, error) { return p.raw, nil }

// NetworkDeletion is how far a network got with deleting a post.
type NetworkDeletion struct {
	State string `json:"state"`
}

// NewPublication makes a post.
type NewPublication struct {
	WorkspaceID        string         `json:"workspace_id"`
	Title              string         `json:"title"`
	SourceText         string         `json:"source_text"`
	Intent             string         `json:"intent,omitempty"`
	CreationPreset     string         `json:"creation_preset,omitempty"`
	ContentProfile     string         `json:"content_profile"`
	SourceURL          string         `json:"source_url,omitempty"`
	ScheduledAt        *time.Time     `json:"scheduled_at,omitempty"`
	SocialAccountIDs   []string       `json:"social_account_ids,omitempty"`
	RandomDelayMinutes *int           `json:"random_delay_minutes,omitempty"`
	Segments           []SegmentInput `json:"segments,omitempty"`
	Media              []MediaInput   `json:"media,omitempty"`
	Renditions         []NewRendition `json:"renditions,omitempty"`
	Metadata           map[string]any `json:"metadata,omitempty"`
}

// AddPublication makes a post as a draft.
func (c *Client) AddPublication(ctx context.Context, input NewPublication) (*Publication, error) {
	_, post, err := Call[Publication](ctx, c, http.MethodPost, "/publications", nil, input)
	return post, err
}

// ReadPublication reads one post.
func (c *Client) ReadPublication(ctx context.Context, id string) (*Publication, error) {
	_, post, err := Call[Publication](ctx, c, http.MethodGet, PublicationPath(id), nil, nil)
	return post, err
}

// PublicationPath is the address of a post or of something below it.
func PublicationPath(id string, below ...string) string {
	path := "/publications/" + url.PathEscape(id)
	for _, part := range below {
		path += "/" + url.PathEscape(part)
	}
	return path
}

// ActionResult is what the server answers to an order about a post.
type ActionResult struct {
	Message string `json:"message"`
	JobID   string `json:"job_id"`
}

// PlanPublication starts the plan of a post that has its time.
func (c *Client) PlanPublication(ctx context.Context, id string, revision int) (*ActionResult, error) {
	_, result, err := Call[ActionResult](ctx, c, http.MethodPost, PublicationPath(id, "schedule"), nil, map[string]int{"expected_revision": revision})
	return result, err
}

const mediaLookupPage = 200

// FindMediaIDs tells which of the IDs are files in the workspace's library.
func (c *Client) FindMediaIDs(ctx context.Context, workspaceID string, ids []string) (map[string]bool, error) {
	found, missing := map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		missing[id] = true
	}
	query := url.Values{"workspace_id": {workspaceID}, "limit": {strconv.Itoa(mediaLookupPage)}}
	if len(missing) == 1 {
		query.Set("media_id", ids[0])
	}
	for offset := 0; len(missing) > 0; {
		query.Set("offset", strconv.Itoa(offset))
		_, page, err := Call[struct {
			Media []struct {
				ID string `json:"id"`
			} `json:"media"`
			Total int `json:"total"`
		}](ctx, c, http.MethodGet, "/media", query, nil)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Media {
			if missing[item.ID] {
				found[item.ID] = true
				delete(missing, item.ID)
			}
		}
		offset += len(page.Media)
		if len(page.Media) == 0 || offset >= page.Total {
			break
		}
	}
	return found, nil
}
