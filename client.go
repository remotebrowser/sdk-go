package remotebrowser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const Version = "0.1.0"

const (
	DefaultTimeout    = 60 * time.Second
	DefaultMaxRetries = 2
	InitialRetryDelay = 500 * time.Millisecond
	MaxBackoffDelay   = 8 * time.Second
	MaxJitterFraction = 0.25

	maxHonoredRetryAfter = 60 * time.Second
)

type Client struct {
	Browsers *BrowsersService

	apiKey     string
	rawBaseURL string
	baseURL    *url.URL
	timeout    time.Duration
	maxRetries int
	header     http.Header
	httpClient *http.Client
}

type Option func(*Client) error

func WithAPIKey(apiKey string) Option {
	return func(c *Client) error {
		c.apiKey = apiKey
		return nil
	}
}

func WithBaseURL(baseURL string) Option {
	return func(c *Client) error {
		c.rawBaseURL = baseURL
		return nil
	}
}

func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) error {
		c.timeout = timeout
		return nil
	}
}

func WithMaxRetries(maxRetries int) Option {
	return func(c *Client) error {
		if maxRetries < 0 {
			return fmt.Errorf("%w: max retries cannot be negative", ErrInvalidArgument)
		}
		c.maxRetries = maxRetries
		return nil
	}
}

func WithHeader(name, value string) Option {
	return func(c *Client) error {
		if !validHeaderName(name) {
			return fmt.Errorf("%w: invalid header name: %q", ErrInvalidArgument, name)
		}
		if strings.ContainsAny(value, "\r\n\x00") {
			return fmt.Errorf("%w: invalid value for the header %q", ErrInvalidArgument, name)
		}
		c.header.Set(name, value)
		return nil
	}
}

func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) error {
		if httpClient == nil {
			return fmt.Errorf("%w: the HTTP client is nil", ErrInvalidArgument)
		}
		c.httpClient = httpClient
		return nil
	}
}

func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		timeout:    DefaultTimeout,
		maxRetries: DefaultMaxRetries,
		header:     http.Header{},
		httpClient: &http.Client{},
	}
	c.header.Set("Accept", "application/json")
	c.header.Set("User-Agent", "remotebrowser-go/"+Version)
	if err := c.apply(opts); err != nil {
		return nil, err
	}
	if c.apiKey == "" {
		c.apiKey = os.Getenv("REMOTEBROWSER_API_KEY")
	}
	if c.rawBaseURL == "" {
		c.rawBaseURL = os.Getenv("REMOTEBROWSER_URL")
	}
	if c.apiKey == "" {
		return nil, fmt.Errorf("%w: the REMOTEBROWSER_API_KEY environment variable is missing or empty; "+
			"either provide it, or set the API key with remotebrowser.WithAPIKey(...)", ErrMissingConfig)
	}
	if c.rawBaseURL == "" {
		return nil, fmt.Errorf("%w: the REMOTEBROWSER_URL environment variable is missing or empty; "+
			"either provide it, or set the base URL with remotebrowser.WithBaseURL(...)", ErrMissingConfig)
	}
	if err := c.finish(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) WithOptions(opts ...Option) (*Client, error) {
	clone := *c
	clone.header = c.header.Clone()
	if err := clone.apply(opts); err != nil {
		return nil, err
	}
	if clone.apiKey == "" || clone.rawBaseURL == "" {
		return nil, fmt.Errorf("%w: the API key and the base URL cannot be empty", ErrMissingConfig)
	}
	if err := clone.finish(); err != nil {
		return nil, err
	}
	return &clone, nil
}

func (c *Client) apply(opts []Option) error {
	for _, opt := range opts {
		if err := opt(c); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) finish() error {
	u, err := url.Parse(c.rawBaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%w: the base URL is not a valid http:// or https:// URL: %q", ErrInvalidArgument, c.rawBaseURL)
	}
	if strings.ContainsAny(c.apiKey, "\r\n\x00") {
		return fmt.Errorf("%w: the API key has characters that are not allowed in a header", ErrInvalidArgument)
	}
	c.baseURL = u
	c.header.Set("Authorization", "Bearer "+c.apiKey)
	c.Browsers = &BrowsersService{client: c, Config: &ConfigService{client: c}}
	return nil
}

func (c *Client) AuthHeaders() map[string]string {
	return map[string]string{"Authorization": "Bearer " + c.apiKey}
}

func (c *Client) APIKey() string         { return c.apiKey }
func (c *Client) BaseURL() string        { return c.baseURL.String() }
func (c *Client) Timeout() time.Duration { return c.timeout }
func (c *Client) MaxRetries() int        { return c.maxRetries }

func (c *Client) Request(ctx context.Context, method, escapedPath string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%w: cannot encode the request body: %w", ErrInvalidArgument, err)
		}
	}
	for attempt := 0; ; attempt++ {
		raw, err := c.send(ctx, method, escapedPath, payload)
		if err == nil {
			if out == nil {
				return nil
			}
			if err := json.Unmarshal(raw, out); err != nil {
				return fmt.Errorf("%w: %w", ErrInvalidResponse, err)
			}
			return nil
		}
		if attempt >= c.maxRetries || !shouldRetry(err) {
			return err
		}
		if err := sleep(ctx, retryDelay(err, attempt)); err != nil {
			return err
		}
	}
}

func (c *Client) send(ctx context.Context, method, escapedPath string, payload []byte) ([]byte, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(attemptCtx, method, c.endpoint(escapedPath).String(), reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidArgument, err)
	}
	req.Header = c.header.Clone()
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, transportError(ctx, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, transportError(ctx, err)
	}
	if resp.StatusCode >= 400 {
		return nil, newAPIError(resp.StatusCode, raw, resp.Header)
	}
	return raw, nil
}

func (c *Client) endpoint(escapedPath string) *url.URL {
	u := *c.baseURL
	u.RawPath = strings.TrimRight(c.baseURL.EscapedPath(), "/") + escapedPath
	u.Path, _ = url.PathUnescape(u.RawPath)
	return &u
}

func transportError(callerCtx context.Context, err error) error {
	callerStoppedTheCall := callerCtx.Err() != nil
	if callerStoppedTheCall {
		return err
	}
	var netErr net.Error
	attemptTimedOut := errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
	if attemptTimedOut {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	return fmt.Errorf("%w: %w", ErrConnection, err)
}

func retryDelay(err error, attempt int) time.Duration {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		text := strings.TrimSpace(apiErr.Header.Get("Retry-After"))
		if seconds, parseErr := strconv.ParseFloat(text, 64); parseErr == nil &&
			seconds >= 0 && seconds <= maxHonoredRetryAfter.Seconds() {
			return time.Duration(seconds * float64(time.Second))
		}
	}
	backoff := MaxBackoffDelay
	if attempt < 5 {
		backoff = min(InitialRetryDelay<<attempt, MaxBackoffDelay)
	}
	return time.Duration(float64(backoff) * (1 - MaxJitterFraction*rand.Float64()))
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c <= ' ' || c >= 0x7f || strings.IndexByte(`"(),/:;<=>?@[\]{}`, c) >= 0 {
			return false
		}
	}
	return true
}
