package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

type requestKeyContext struct{}

const keyedAttempts = 3

var keyedRetryDelay = time.Second

type namedRequest struct {
	key     string
	repeats bool
}

// WithRequestKey names the write made with this context. The server answers a
// repeated key with the first result, so an interrupted request is sent again
// without writing twice. Use it only for operations that accept Idempotency-Key.
func WithRequestKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, requestKeyContext{}, namedRequest{key: key, repeats: key != ""})
}

// WithUnprovenKey names a write to an operation that perhaps ignores the name.
// It is sent once: only who knows the operation can say that a repeat is safe.
func WithUnprovenKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, requestKeyContext{}, namedRequest{key: key})
}

func requestName(ctx context.Context) namedRequest {
	name, _ := ctx.Value(requestKeyContext{}).(namedRequest)
	return name
}

// interruptedResponse means that success headers arrived, but the response
// was lost or could not be decoded. The write may already be committed.
type interruptedResponse struct{ err error }

func (e *interruptedResponse) Error() string { return e.err.Error() }
func (e *interruptedResponse) Unwrap() error { return e.err }

// Interrupted reports a failure that says nothing about whether the server
// finished the request.
func Interrupted(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var answer *Error
	if errors.As(err, &answer) {
		switch answer.StatusCode {
		case http.StatusRequestTimeout, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		default:
			return false
		}
	}
	var responseErr *interruptedResponse
	var transportErr *url.Error
	return errors.As(err, &responseErr) || errors.As(err, &transportErr)
}
