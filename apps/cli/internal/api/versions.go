package api

import "encoding/json"

// The API names a post's parts differently in answers and in requests, and an
// answer mixes what the author wrote with what the server made of it. The types
// ending in Input are what a request takes.

// MediaFile is a file in a post.
type MediaFile struct {
	ID                   string          `json:"id"`
	Role                 string          `json:"role"`
	AltText              *string         `json:"alt_text"`
	Settings             json.RawMessage `json:"settings"`
	ThumbnailTimestampMS *int64          `json:"thumbnail_timestamp_ms"`
}

// MediaInput puts a file into a post.
type MediaInput struct {
	MediaID              string          `json:"media_id"`
	Role                 string          `json:"role,omitempty"`
	AltText              *string         `json:"alt_text,omitempty"`
	Settings             json.RawMessage `json:"settings,omitempty"`
	ThumbnailTimestampMS *int64          `json:"thumbnail_timestamp_ms,omitempty"`
}

// Segment is a block of a post: its only one, or one part of a thread.
type Segment struct {
	ID          string          `json:"id"`
	Body        string          `json:"body"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	URL         string          `json:"url"`
	Settings    json.RawMessage `json:"settings"`
	Media       []MediaFile     `json:"media"`
}

// SegmentInput writes a block.
type SegmentInput struct {
	ID          string          `json:"id,omitempty"`
	Body        string          `json:"body,omitempty"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	URL         string          `json:"url,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty"`
	Media       []MediaInput    `json:"media,omitempty"`
}

// Rendition is the version of a post for one channel.
type Rendition struct {
	ID               string `json:"id"`
	SocialAccountID  string `json:"social_account_id"`
	Platform         string `json:"platform"`
	Status           string `json:"status"`
	DeliveryMode     string `json:"delivery_mode"`
	AwaitingApproval bool   `json:"awaiting_approval"`
	ExternalURL      string `json:"external_url"`
	ErrorMessage     string `json:"error_message"`
	ErrorCode        string `json:"error_code"`
	ErrorRetryAt     string `json:"error_retry_at"`
	Account          struct {
		Username string `json:"username"`
	} `json:"account"`

	TargetKey        string          `json:"target_key"`
	Profile          string          `json:"profile"`
	OutputProfile    string          `json:"output_profile"`
	FormatLocked     bool            `json:"format_locked"`
	Settings         json.RawMessage `json:"settings"`
	ScheduleOverride string          `json:"schedule_override"`
	Segments         []RenditionPart `json:"segments"`
}

// RenditionPart is a block of a version. An override that is nil follows the
// post, an empty one stays empty.
type RenditionPart struct {
	PublicationSegmentID string          `json:"publication_segment_id"`
	Body                 string          `json:"body"`
	BodyOverride         *string         `json:"body_override"`
	TitleOverride        *string         `json:"title_override"`
	DescriptionOverride  *string         `json:"description_override"`
	URLOverride          *string         `json:"url_override"`
	Settings             json.RawMessage `json:"settings"`
	SourceOverrides      json.RawMessage `json:"source_overrides"`
	MediaInherited       bool            `json:"media_inherited"`
	Media                []MediaFile     `json:"media"`
}

// NewRendition writes a version.
type NewRendition struct {
	ID               string             `json:"id,omitempty"`
	SocialAccountID  string             `json:"social_account_id"`
	TargetKey        string             `json:"target_key,omitempty"`
	Profile          string             `json:"profile,omitempty"`
	OutputProfile    string             `json:"output_profile,omitempty"`
	FormatLocked     *bool              `json:"format_locked,omitempty"`
	DeliveryMode     string             `json:"delivery_mode,omitempty"`
	ScheduleOverride string             `json:"schedule_override,omitempty"`
	Title            string             `json:"title,omitempty"`
	Body             string             `json:"body,omitempty"`
	Description      string             `json:"description,omitempty"`
	Settings         any                `json:"settings,omitempty"`
	Media            []MediaInput       `json:"media,omitempty"`
	Segments         []NewRenditionPart `json:"segments,omitempty"`
}

// NewRenditionPart writes a block of a version.
type NewRenditionPart struct {
	ID                   string          `json:"id,omitempty"`
	PublicationSegmentID string          `json:"publication_segment_id,omitempty"`
	Body                 *string         `json:"body,omitempty"`
	BodyOverride         *string         `json:"body_override,omitempty"`
	Title                *string         `json:"title,omitempty"`
	TitleOverride        *string         `json:"title_override,omitempty"`
	Description          *string         `json:"description,omitempty"`
	DescriptionOverride  *string         `json:"description_override,omitempty"`
	URL                  *string         `json:"url,omitempty"`
	URLOverride          *string         `json:"url_override,omitempty"`
	Settings             json.RawMessage `json:"settings,omitempty"`
	SourceOverrides      json.RawMessage `json:"source_overrides,omitempty"`
	MediaInherited       *bool           `json:"media_inherited,omitempty"`
	Media                *[]MediaInput   `json:"media,omitempty"`
}
