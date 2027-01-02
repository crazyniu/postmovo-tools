package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	partsAtATime     = 4
	partAttempts     = 4
	completeAttempts = 5
	abortTimeout     = 10 * time.Second
	checkTimeout     = 20 * time.Minute
	longestCheckWait = time.Minute
)

var (
	partRetryDelay = 500 * time.Millisecond
	checkDelay     = 2 * time.Second
)

// The table of Go depends on the computer, so the types PostMovo takes are here.
var mimeTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".heic": "image/heic", ".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
	".m4v": "video/x-m4v", ".pdf": "application/pdf",
}

func mimeType(path string) string {
	ending := strings.ToLower(filepath.Ext(path))
	return cmp.Or(mimeTypes[ending], mime.TypeByExtension(ending), "application/octet-stream")
}

// Media is a file in the library.
type Media struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	AltText string `json:"alt_text"`
}

type uploadSession struct {
	MediaID     string `json:"media_id"`
	Deduped     bool   `json:"deduped"`
	CompleteURL string `json:"complete_url"`
	Upload      struct {
		Mode      string            `json:"mode"`
		Method    string            `json:"method"`
		URL       string            `json:"url"`
		Headers   map[string]string `json:"headers"`
		Multipart *multipartPlan    `json:"multipart"`
	} `json:"upload"`
}

type multipartPlan struct {
	PartSize           int64  `json:"part_size"`
	PartCount          int    `json:"part_count"`
	PartsURL           string `json:"parts_url"`
	MaxPartsPerRequest int    `json:"max_parts_per_request"`
}

type partAddress struct {
	PartNumber int               `json:"part_number"`
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers"`
}

// CheckFile says why a file cannot be sent.
func CheckFile(path string) (int64, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return 0, err
	case info.IsDir():
		return 0, fmt.Errorf("%s is a folder", path)
	case info.Size() == 0:
		return 0, fmt.Errorf("%s is empty", path)
	}
	return info.Size(), nil
}

// upload is one file on its way.
type upload struct {
	client      *Client
	workspaceID string
	path        string
	file        *os.File
	size        int64
	session     *uploadSession
}

// UploadFile sends a file to the library. The library may have it already.
func (c *Client) UploadFile(ctx context.Context, workspaceID, path, altText string) (Item[Media], error) {
	size, err := CheckFile(path)
	if err != nil {
		return Item[Media]{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return Item[Media]{}, err
	}
	defer func() { _ = file.Close() }()
	_, session, err := Call[uploadSession](ctx, c, http.MethodPost, "/media/upload-session", nil, map[string]any{
		"workspace_id": workspaceID, "filename": filepath.Base(path), "mime_type": mimeType(path), "size": size, "alt_text": altText, "accept_multipart": true,
	})
	if err != nil {
		return Item[Media]{}, err
	}
	if session.Deduped {
		return c.knownMedia(ctx, workspaceID, session.MediaID, altText)
	}
	sending := &upload{client: c, workspaceID: workspaceID, path: path, file: file, size: size, session: session}
	switch session.Upload.Mode {
	case "", "single":
		err = sending.whole(ctx)
	case "multipart":
		err = sending.inParts(ctx)
	default:
		err = fmt.Errorf("this version cannot send a file the way the server asks for (%s); update postmovo", session.Upload.Mode)
	}
	if err != nil {
		sending.abort(ctx)
		return Item[Media]{}, err
	}
	media, err := sending.complete(ctx)
	if err != nil && ctx.Err() != nil {
		sending.abort(ctx)
	}
	return media, err
}

// knownMedia gives a file that was there before its new description.
func (c *Client) knownMedia(ctx context.Context, workspaceID, id, altText string) (Item[Media], error) {
	if altText != "" {
		if err := c.SetAltText(ctx, id, altText); err != nil {
			return Item[Media]{}, err
		}
	}
	_, page, err := Call[struct {
		Media []Item[Media] `json:"media"`
	}](ctx, c, http.MethodGet, "/media", url.Values{"workspace_id": {workspaceID}, "media_id": {id}}, nil)
	if err != nil {
		return Item[Media]{}, err
	}
	for _, item := range page.Media {
		if item.View.ID == id {
			return item, nil
		}
	}
	raw, err := json.Marshal(Media{ID: id, AltText: altText})
	return Item[Media]{View: Media{ID: id, AltText: altText}, raw: raw}, err
}

// SetAltText describes a file for people who cannot see it.
func (c *Client) SetAltText(ctx context.Context, id, altText string) error {
	_, _, err := Call[struct{}](ctx, c, http.MethodPatch, "/media/"+url.PathEscape(id), nil, map[string]string{"alt_text": altText})
	return err
}

func (u *upload) whole(ctx context.Context) error {
	target := u.session.Upload
	var sent int64
	body := &countingReader{Reader: io.NewSectionReader(u.file, 0, u.size), count: func(n int64) {
		sent += n
		u.progress(sent)
	}}
	err := u.put(ctx, target.Method, target.URL, target.Headers, body, u.size)
	// A file that became shorter breaks the request: name the cause.
	if changed := u.unchanged(); changed != nil {
		return changed
	}
	return err
}

type countingReader struct {
	io.Reader
	count func(int64)
}

func (r *countingReader) Read(buffer []byte) (int, error) {
	n, err := r.Reader.Read(buffer)
	r.count(int64(n))
	return n, err
}

func (u *upload) progress(sent int64) {
	if u.client.UploadProgress != nil {
		u.client.UploadProgress(sent, u.size)
	}
}

func (u *upload) unchanged() error {
	if info, err := u.file.Stat(); err != nil || info.Size() != u.size {
		return errors.New("the file changed while it was sent; try again when it is finished")
	}
	return nil
}

// put sends bytes to the address the server gave. Only the context ends it.
func (u *upload) put(ctx context.Context, method, target string, headers map[string]string, body io.Reader, size int64) error {
	request, err := u.client.newRequest(ctx, cmp.Or(method, http.MethodPut), target, body)
	if err != nil {
		return err
	}
	request.ContentLength = size
	for name, value := range headers {
		if !strings.EqualFold(name, "Host") && !strings.EqualFold(name, "Content-Length") {
			request.Header.Set(name, value)
		}
	}
	_, _, err = u.client.do(request)
	return err
}

// inParts sends the parts side by side. A failure of one stops the others.
func (u *upload) inParts(ctx context.Context) error {
	plan := u.session.Upload.Multipart
	if plan == nil || plan.PartSize < 1 || plan.MaxPartsPerRequest < 1 || plan.PartsURL == "" ||
		int64(plan.PartCount) != (u.size+plan.PartSize-1)/plan.PartSize {
		return errors.New("the server's plan for the parts of this file is not complete")
	}
	sending, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	parts := make(chan partAddress)
	var workers sync.WaitGroup
	var lock sync.Mutex
	var sent int64
	for range min(partsAtATime, plan.PartCount) {
		workers.Go(func() {
			for part := range parts {
				size, err := u.part(sending, part)
				if err != nil {
					stop(fmt.Errorf("part %d of %d: %w", part.PartNumber, plan.PartCount, err))
					return
				}
				lock.Lock()
				sent += size
				u.progress(sent)
				lock.Unlock()
			}
		})
	}
	if err := u.handOut(sending, plan, parts); err != nil {
		stop(err)
	}
	close(parts)
	workers.Wait()
	if err := context.Cause(sending); err != nil {
		return err
	}
	return u.unchanged()
}

// handOut signs addresses only as fast as the parts are sent, because they
// expire.
func (u *upload) handOut(ctx context.Context, plan *multipartPlan, parts chan<- partAddress) error {
	for first := 1; first <= plan.PartCount; first += plan.MaxPartsPerRequest {
		numbers := make([]int, min(plan.MaxPartsPerRequest, plan.PartCount-first+1))
		for i := range numbers {
			numbers[i] = first + i
		}
		signed, err := u.sign(ctx, numbers)
		if err != nil {
			return err
		}
		for _, part := range signed {
			select {
			case parts <- part:
			case <-ctx.Done():
				return nil
			}
		}
	}
	return nil
}

func (u *upload) sign(ctx context.Context, numbers []int) ([]partAddress, error) {
	var answer struct {
		Parts []partAddress `json:"parts"`
	}
	_, err := u.client.sendOnce(ctx, http.MethodPost, u.session.Upload.Multipart.PartsURL, map[string]any{"workspace_id": u.workspaceID, "part_numbers": numbers}, &answer)
	if err != nil {
		return nil, err
	}
	signed := make([]partAddress, len(numbers))
	for _, part := range answer.Parts {
		for i, number := range numbers {
			if number == part.PartNumber {
				signed[i] = part
			}
		}
	}
	for i, part := range signed {
		if part.URL == "" {
			return nil, fmt.Errorf("the server gave no address for part %d", numbers[i])
		}
	}
	return signed, nil
}

// part sends one part, again after a failure that passes.
func (u *upload) part(ctx context.Context, part partAddress) (int64, error) {
	partSize := u.session.Upload.Multipart.PartSize
	start := int64(part.PartNumber-1) * partSize
	size := min(partSize, u.size-start)
	for attempt := 1; ; attempt++ {
		err := u.put(ctx, part.Method, part.URL, part.Headers, io.NewSectionReader(u.file, start, size), size)
		if err == nil || ctx.Err() != nil || attempt == partAttempts {
			return size, err
		}
		if changed := u.unchanged(); changed != nil {
			return 0, changed
		}
		var answer *Error
		refused := errors.As(err, &answer)
		if refused && answer.StatusCode == http.StatusForbidden { // its address has expired
			signed, err := u.sign(ctx, []int{part.PartNumber})
			if err != nil {
				return 0, err
			}
			part = signed[0]
			continue
		}
		if refused && answer.StatusCode != http.StatusRequestTimeout && answer.StatusCode != http.StatusTooManyRequests && answer.StatusCode < 500 {
			return 0, err
		}
		if !pause(ctx, partRetryDelay<<(attempt-1)) {
			return 0, err
		}
	}
}

// abort tells the server to drop what it has, because the file keeps its room until then.
func (u *upload) abort(ctx context.Context) {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
	defer stop()
	_, _ = u.client.sendOnce(ctx, http.MethodPost, "/media/upload-session/"+url.PathEscape(u.session.MediaID)+"/abort", map[string]string{"workspace_id": u.workspaceID}, nil)
}

// complete asks until the server has checked the file. Asking again is safe.
func (u *upload) complete(ctx context.Context) (Item[Media], error) {
	started, interrupted := time.Now(), 0
	for {
		var media Item[Media]
		meta, err := u.client.sendOnce(ctx, http.MethodPost, u.session.CompleteURL, map[string]any{"workspace_id": u.workspaceID, "accept_pending": true}, &media)
		wait := checkDelay
		var answer *Error
		switch {
		case err == nil && meta.Status != http.StatusAccepted:
			return media, nil
		case err == nil:
			interrupted = 0
			if seconds, bad := strconv.Atoi(meta.Header.Get("Retry-After")); bad == nil && seconds >= 0 {
				wait = min(time.Duration(seconds)*time.Second, longestCheckWait)
			}
		case errors.As(err, &answer) && answer.StatusCode == http.StatusTooManyRequests:
			wait = min(max(answer.RetryAfter, checkDelay), longestCheckWait)
		case Interrupted(err):
			if interrupted++; interrupted == completeAttempts {
				return Item[Media]{}, err
			}
		default:
			return Item[Media]{}, err
		}
		if time.Since(started)+wait > checkTimeout {
			return Item[Media]{}, fmt.Errorf("%s was sent, but the server is still checking it; look for it later with `postmovo media list`", u.path)
		}
		if !pause(ctx, wait) {
			return Item[Media]{}, context.Cause(ctx)
		}
	}
}
