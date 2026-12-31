package stashbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Sentinels for errors.Is; but for ErrInvalidArgument, the error itself is an
// *HTTPError or *APIError.
var (
	// ErrUnauthorized: the server rejected the API key.
	ErrUnauthorized = errors.New("stashbox: the API key was rejected")
	// ErrForbidden: the call needs a role the user lacks, or an API key.
	ErrForbidden = errors.New("stashbox: not allowed for this user")
	// ErrRateLimited: too many requests; see RetryAfter on either error.
	ErrRateLimited = errors.New("stashbox: rate limited")
	// ErrRedirect: the endpoint redirects somewhere the API key or the query
	// would not survive; use the final URL as the endpoint.
	ErrRedirect = errors.New("stashbox: refusing a redirect that changes the host, the method or https; use the final URL as the endpoint")
	// ErrInvalidArgument: the call was refused for one of its arguments. The
	// error says which, and is neither an *HTTPError nor an *APIError.
	ErrInvalidArgument = errors.New("stashbox: invalid argument")
)

// refusal is an error about an argument.
type refusal struct{ error }

func (r refusal) Is(target error) bool { return target == ErrInvalidArgument }
func (r refusal) Unwrap() error        { return r.error }

func refuse(format string, args ...any) error {
	return refusal{fmt.Errorf("stashbox: "+format, args...)}
}

// notAuthorized is stash-box's message for a missing role, sent with a 200.
const notAuthorized = "not authorized"

// GraphQLError is one entry from a GraphQL errors array.
type GraphQLError struct {
	Message    string         `json:"message"`
	Path       []any          `json:"path,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

// APIError is one or more GraphQL errors answered by the server.
type APIError struct {
	Errors []GraphQLError
	// StatusCode is the HTTP status: 200 for errors from a resolver, 422 for a
	// query the server rejected before running it.
	StatusCode int
	// RetryAfter is the server's Retry-After, zero if it sent none.
	RetryAfter time.Duration
}

// Messages returns the message strings.
func (e *APIError) Messages() []string {
	out := make([]string, len(e.Errors))
	for i, item := range e.Errors {
		out[i] = item.Message
	}
	return out
}

func (e *APIError) Error() string {
	return "stash-box: " + strings.Join(e.Messages(), "; ")
}

// Is matches [ErrUnauthorized], [ErrForbidden] and [ErrRateLimited].
func (e *APIError) Is(target error) bool {
	if target == ErrForbidden {
		for _, m := range e.Messages() {
			if m == notAuthorized {
				return true
			}
		}
	}
	return target == sentinelFor(e.StatusCode)
}

// HTTPError is a non-2xx response; Body holds the start of what the server said.
type HTTPError struct {
	StatusCode int
	Status     string
	Body       string
	// RetryAfter is the server's Retry-After, zero if it sent none.
	RetryAfter time.Duration
}

func (e *HTTPError) Error() string {
	if e.Body == "" {
		return "stashbox: unexpected status " + e.Status
	}
	return "stashbox: unexpected status " + e.Status + ": " + e.Body
}

// Is matches [ErrUnauthorized], [ErrForbidden], [ErrRateLimited] and, when the
// HTTP client hands redirects back, [ErrRedirect].
func (e *HTTPError) Is(target error) bool { return target == sentinelFor(e.StatusCode) }

// sentinelFor is the sentinel an HTTP status stands for, nil if none.
func sentinelFor(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusTooManyRequests:
		return ErrRateLimited
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return ErrRedirect
	}
	return nil
}

// IsRetryable reports whether err looks temporary. It does not know what the
// call was: a write that timed out may have been carried out all the same. See
// docs/usage.md#errors.
func IsRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	status := 0
	var httpErr *HTTPError
	var apiErr *APIError
	switch {
	case errors.As(err, &httpErr):
		status = httpErr.StatusCode
	case errors.As(err, &apiErr):
		status = apiErr.StatusCode
	default:
		var netErr net.Error
		return errors.As(err, &netErr) && netErr.Timeout()
	}
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func retryAfter(h string) time.Duration {
	if s, err := strconv.Atoi(h); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(time.Until(t), 0)
	}
	return 0
}

func (c *Client) apiError(errs []GraphQLError, resp *http.Response) *APIError {
	items := make([]GraphQLError, len(errs))
	for i, e := range errs {
		e.Message = c.redactString(e.Message)
		for j, v := range e.Path {
			e.Path[j] = c.redactValue(v)
		}
		for k, v := range e.Extensions {
			e.Extensions[k] = c.redactValue(v)
		}
		items[i] = e
	}
	return &APIError{Errors: items, StatusCode: resp.StatusCode, RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
}

func (c *Client) redactString(s string) string {
	if c.apiKey == "" {
		return s
	}
	s = strings.ReplaceAll(s, c.apiKey, "[redacted]")
	return strings.ReplaceAll(s, url.QueryEscape(c.apiKey), "[redacted]")
}

// redactValue scrubs the strings in decoded JSON.
func (c *Client) redactValue(v any) any {
	switch v := v.(type) {
	case string:
		return c.redactString(v)
	case []any:
		for i := range v {
			v[i] = c.redactValue(v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = c.redactValue(v[k])
		}
	}
	return v
}

func (c *Client) redact(err error) error {
	if msg := c.redactString(err.Error()); msg != err.Error() {
		return &redactedError{msg: msg, err: err}
	}
	return err
}

// redactedError prints with the API key scrubbed and still unwraps to the
// original, so errors.Is and errors.As keep working.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }
