// Package stashbox is a Go client for the GraphQL API of a stash-box server
// (https://github.com/stashapp/stash-box). See README.md and docs/ for how to
// use it.
//
//	c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey(key))
//	scene, found, err := c.FindScene(ctx, id)
package stashbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// TestedStashBoxVersion is the stash-box release this version is tested against.
const TestedStashBoxVersion = "v0.10.3"

// DefaultMaxResponseBytes caps how much of a response is read.
const DefaultMaxResponseBytes = 50 << 20 // 50 MiB

const maxErrorBody = 2048

// Client talks to one stash-box. It is safe for concurrent use.
type Client struct {
	endpoint string
	apiKey   string
	http     *http.Client
	maxBytes int64
	agent    string

	sceneFields, performerFields, studioFields, tagFields string
}

// Option configures a Client.
type Option func(*Client)

// WithAPIKey authenticates as the owner of the given API key.
func WithAPIKey(key string) Option {
	return func(c *Client) { c.apiKey = key }
}

// WithHTTPClient supplies the HTTP client for every request. The default has a
// 30s timeout, which caps every context deadline, and no retry.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithUserAgent names your program to the server, such as "example/1.2".
func WithUserAgent(agent string) Option {
	return func(c *Client) { c.agent = agent }
}

// WithMaxResponseBytes overrides [DefaultMaxResponseBytes].
func WithMaxResponseBytes(n int64) Option {
	return func(c *Client) {
		if n > 0 {
			c.maxBytes = n
		}
	}
}

// WithSceneFields replaces [SceneFields] in every scene query. Keep id in it.
func WithSceneFields(selection string) Option {
	return func(c *Client) { c.sceneFields = selection }
}

// WithPerformerFields replaces [PerformerFields] in every performer query. Keep id in it.
func WithPerformerFields(selection string) Option {
	return func(c *Client) { c.performerFields = selection }
}

// WithStudioFields replaces [StudioFields] in every studio query. Keep id in it.
func WithStudioFields(selection string) Option {
	return func(c *Client) { c.studioFields = selection }
}

// WithTagFields replaces [TagFields] in every tag query. Keep id in it.
func WithTagFields(selection string) Option {
	return func(c *Client) { c.tagFields = selection }
}

// NewClient returns a client for the stash-box at endpoint; "/graphql" is
// appended unless already there.
func NewClient(endpoint string, opts ...Option) *Client {
	root := strings.TrimSuffix(strings.TrimRight(endpoint, "/"), "/graphql")
	c := &Client{
		endpoint:        root + "/graphql",
		http:            &http.Client{Timeout: 30 * time.Second},
		maxBytes:        DefaultMaxResponseBytes,
		sceneFields:     SceneFields,
		performerFields: PerformerFields,
		studioFields:    StudioFields,
		tagFields:       TagFields,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Endpoint returns the GraphQL URL requests go to.
func (c *Client) Endpoint() string { return c.endpoint }

type graphqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type graphqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []GraphQLError  `json:"errors"`
}

// Execute runs a raw GraphQL query or mutation and returns the data object.
func (c *Client) Execute(ctx context.Context, query string, variables map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(graphqlRequest{Query: query, Variables: variables})
	if err != nil {
		return nil, fmt.Errorf("stashbox: marshalling request: %w", err)
	}
	return c.post(ctx, "application/json", body)
}

func (c *Client) post(ctx context.Context, contentType string, body []byte) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("stashbox: building request: %w", c.redact(err))
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	if c.agent != "" {
		req.Header.Set("User-Agent", c.agent)
	}
	if c.apiKey != "" {
		req.Header.Set("ApiKey", c.apiKey)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("stashbox: %w", c.redact(err))
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, c.statusError(resp, raw)
	}
	if err != nil {
		return nil, fmt.Errorf("stashbox: reading response: %w", c.redact(err))
	}
	if int64(len(raw)) > c.maxBytes {
		return nil, fmt.Errorf("stashbox: response exceeds %d bytes", c.maxBytes)
	}

	var r graphqlResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("stashbox: parsing response: %w", err)
	}
	if len(r.Errors) > 0 {
		return nil, c.apiError(r.Errors, resp)
	}
	if len(r.Data) == 0 || string(r.Data) == "null" {
		return nil, errors.New("stashbox: the response has no data")
	}
	return r.Data, nil
}

// statusError reads a non-2xx answer: GraphQL errors when the body holds them
// (a query the server rejects comes as 422), else the start of the body.
func (c *Client) statusError(resp *http.Response, raw []byte) error {
	var r graphqlResponse
	if json.Unmarshal(raw, &r) == nil && len(r.Errors) > 0 {
		return c.apiError(r.Errors, resp)
	}
	body := c.redactString(strings.TrimSpace(string(raw)))
	if len(body) > maxErrorBody {
		body = body[:maxErrorBody]
	}
	return &HTTPError{
		StatusCode: resp.StatusCode,
		Status:     c.redactString(resp.Status),
		Body:       body,
		RetryAfter: retryAfter(resp.Header.Get("Retry-After")),
	}
}

// httpClient is the caller's HTTP client with redirects held to the same host,
// method and scheme: net/http would carry the ApiKey header to another host,
// and turns a POST into a GET on a 301, 302 or 303.
func (c *Client) httpClient() *http.Client {
	hc := *c.http
	next := c.http.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		first := via[0]
		if !strings.EqualFold(req.URL.Host, first.URL.Host) && !upgrade(first, req) ||
			req.Method != first.Method || first.URL.Scheme == "https" && req.URL.Scheme != "https" {
			return ErrRedirect
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &hc
}

// upgrade reports a move from http to https on the same host name.
func upgrade(from, to *http.Request) bool {
	return from.URL.Scheme == "http" && to.URL.Scheme == "https" &&
		strings.EqualFold(from.URL.Hostname(), to.URL.Hostname())
}
