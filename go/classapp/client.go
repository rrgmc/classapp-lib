// Package classapp is a client for the ClassApp (classapp.com.br) GraphQL API
// used by the ClassApp web application.
//
// The ClassApp backend is a single, undocumented GraphQL endpoint. A Client
// wraps it with a typed interface: authentication, HTTP client, endpoint and
// locale are all injectable, GraphQL-level errors are surfaced as Go errors, and
// each supported operation has its own strongly-typed method.
//
// The API is described in docs/API.md of this repository.
package classapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	defaultEndpoint  = "https://web.classapp.com.br/graphql"
	defaultClientID  = "ZmYyYWM3M2JmYjkxY2IwZWJhNzlhZjcw"
	defaultUserAgent = "classapp-lib-go"
	defaultLocale    = "pt"
	// defaultTZOffset is the timezone offset in minutes sent to the API, as
	// used by the web client (-180 == UTC-3, America/Sao_Paulo).
	defaultTZOffset = -180
	// defaultBatchSize is how many message IDs a status mutation carries, as
	// used by the web client.
	defaultBatchSize = 50
)

// Client talks to the ClassApp GraphQL API. Create one with New and use its
// methods. A Client is safe for concurrent use by multiple goroutines.
type Client struct {
	httpClient *http.Client
	endpoint   *url.URL
	token      string
	clientID   string
	userAgent  string
	locale     string
	tzOffset   int
	batchSize  int
	// richMessages records whether the server still accepts the optional
	// message-list fields (see MessagesPage). It is cleared the first time the
	// server rejects them.
	richMessages atomic.Bool
}

// config collects what the options set.
type config struct {
	httpClient *http.Client
	endpoint   string
	clientID   string
	userAgent  string
	locale     string
	tzOffset   int
	batchSize  int
}

// Option configures a Client.
type Option func(*config)

// WithHTTPClient sets the underlying HTTP client. This is the recommended way
// to control timeouts, transports and proxies.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *config) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithEndpoint overrides the GraphQL endpoint URL.
func WithEndpoint(endpoint string) Option {
	return func(c *config) {
		if endpoint != "" {
			c.endpoint = endpoint
		}
	}
}

// WithClientID overrides the client_id query parameter sent with every request.
func WithClientID(clientID string) Option {
	return func(c *config) {
		if clientID != "" {
			c.clientID = clientID
		}
	}
}

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *config) {
		if ua != "" {
			c.userAgent = ua
		}
	}
}

// WithLocale overrides the locale query parameter (e.g. "pt", "en").
func WithLocale(locale string) Option {
	return func(c *config) {
		if locale != "" {
			c.locale = locale
		}
	}
}

// WithTimezoneOffset overrides the tz_offset query parameter, in minutes.
func WithTimezoneOffset(minutes int) Option {
	return func(c *config) {
		c.tzOffset = minutes
	}
}

// WithBatchSize sets how many message IDs a single status mutation carries;
// SetMessagesStatus splits larger batches into several requests. Values of zero
// or less are ignored.
func WithBatchSize(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.batchSize = n
		}
	}
}

// New creates a Client authenticated with the given bearer token.
func New(token string, opts ...Option) (*Client, error) {
	if token == "" {
		return nil, errors.New("classapp: token is required")
	}
	return newClient(token, opts...)
}

// newClient builds a Client with the default configuration and applies opts.
// token may be empty for the login flow (see auth.go), where no bearer token
// exists yet.
func newClient(token string, opts ...Option) (*Client, error) {
	cfg := config{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		endpoint:   defaultEndpoint,
		clientID:   defaultClientID,
		userAgent:  defaultUserAgent,
		locale:     defaultLocale,
		tzOffset:   defaultTZOffset,
		batchSize:  defaultBatchSize,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	endpoint, err := url.Parse(cfg.endpoint)
	if err != nil {
		return nil, fmt.Errorf("classapp: invalid endpoint: %w", err)
	}
	c := &Client{
		httpClient: cfg.httpClient,
		endpoint:   endpoint,
		token:      token,
		clientID:   cfg.clientID,
		userAgent:  cfg.userAgent,
		locale:     cfg.locale,
		tzOffset:   cfg.tzOffset,
		batchSize:  cfg.batchSize,
	}
	c.richMessages.Store(true)
	return c, nil
}

// operation is a GraphQL document together with the name it declares. The
// operations are generated into operations_gen.go.
type operation struct {
	name     string
	document string
}

// graphQLRequest is the JSON body sent to the GraphQL endpoint.
type graphQLRequest struct {
	OperationName string         `json:"operationName"`
	Query         string         `json:"query"`
	Variables     map[string]any `json:"variables,omitempty"`
}

// graphQLResponse is the envelope of every GraphQL response. The concrete data
// is decoded into the caller-supplied target.
type graphQLResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors GraphQLErrors   `json:"errors"`
}

// execute runs a GraphQL operation and decodes the "data" field into out, which
// may be nil. See errors.go for the errors it returns.
func (c *Client) execute(ctx context.Context, op operation, variables map[string]any, out any) error {
	body, err := json.Marshal(graphQLRequest{
		OperationName: op.name,
		Query:         op.document,
		Variables:     variables,
	})
	if err != nil {
		return fmt.Errorf("classapp: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.requestURL(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("classapp: build request: %w", err)
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Content-Type", "application/json")
	// The login mutations (see auth.go) run before a token exists; every other
	// operation carries the bearer token.
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("classapp: do request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("classapp: read response: %w", err)
	}

	// The GraphQL server reports operation-level problems (unknown fields,
	// validation failures) with a non-200 status and an "errors" body. Try to
	// decode the envelope first so those surface as GraphQLErrors regardless of
	// the HTTP status; fall back to a status error when the body is not a
	// GraphQL envelope (e.g. an HTML gateway error).
	var envelope graphQLResponse
	decodeErr := json.Unmarshal(data, &envelope)
	if decodeErr == nil && len(envelope.Errors) > 0 {
		return c.markUnauthorized(resp.StatusCode, envelope.Errors)
	}
	if resp.StatusCode != http.StatusOK {
		return c.markUnauthorized(resp.StatusCode,
			&HTTPStatusError{StatusCode: resp.StatusCode, Body: truncate(data, 512)})
	}
	if decodeErr != nil {
		return fmt.Errorf("%w: %w", ErrInvalidResponse, decodeErr)
	}
	if len(envelope.Data) == 0 || bytes.Equal(envelope.Data, []byte("null")) {
		return fmt.Errorf("%w: no data", ErrInvalidResponse)
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return &DecodeError{Err: err}
		}
	}
	return nil
}

// markUnauthorized wraps err with ErrUnauthorized when the server answered an
// authenticated request with HTTP 401. The token check keeps the login flow,
// which runs without one, reporting a plain rejection.
func (c *Client) markUnauthorized(status int, err error) error {
	if status != http.StatusUnauthorized || c.token == "" {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUnauthorized, err)
}

// requestURL builds the endpoint URL with the configured query parameters.
func (c *Client) requestURL() string {
	u := *c.endpoint
	q := u.Query()
	q.Set("client_id", c.clientID)
	q.Set("tz_offset", strconv.Itoa(c.tzOffset))
	q.Set("locale", c.locale)
	u.RawQuery = q.Encode()
	return u.String()
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}
