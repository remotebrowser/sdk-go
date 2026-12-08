package remotebrowser

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorded struct {
	method, path, body string
	header             http.Header
}

type fakeServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recorded
}

func newServer(t *testing.T, handler http.HandlerFunc) *fakeServer {
	t.Helper()
	s := &fakeServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.requests = append(s.requests, recorded{r.Method, r.URL.EscapedPath(), string(raw), r.Header.Clone()})
		s.mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *fakeServer) calls() []recorded {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recorded(nil), s.requests...)
}

func newTestClient(t *testing.T, s *fakeServer, opts ...Option) *Client {
	t.Helper()
	base := []Option{WithAPIKey("sk-1"), WithBaseURL(s.URL)}
	client, err := NewClient(append(base, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func respond(status int, body string, header ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], header[i+1])
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestNewClientReadsEnvironment(t *testing.T) {
	t.Setenv("REMOTEBROWSER_API_KEY", "sk-env")
	t.Setenv("REMOTEBROWSER_URL", "https://api.example.com/")
	client, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	if client.APIKey() != "sk-env" || client.BaseURL() != "https://api.example.com/" {
		t.Fatalf("got %q %q", client.APIKey(), client.BaseURL())
	}
	if client.Timeout() != DefaultTimeout || client.MaxRetries() != DefaultMaxRetries {
		t.Fatalf("got %v %d", client.Timeout(), client.MaxRetries())
	}
}

func TestNewClientMissingConfig(t *testing.T) {
	t.Setenv("REMOTEBROWSER_API_KEY", "")
	t.Setenv("REMOTEBROWSER_URL", "")
	if _, err := NewClient(WithBaseURL("http://x")); !errors.Is(err, ErrMissingConfig) ||
		!strings.Contains(err.Error(), "REMOTEBROWSER_API_KEY") {
		t.Fatalf("got %v", err)
	}
	if _, err := NewClient(WithAPIKey("sk")); !errors.Is(err, ErrMissingConfig) ||
		!strings.Contains(err.Error(), "REMOTEBROWSER_URL") {
		t.Fatalf("got %v", err)
	}
}

func TestNewClientRejectsInvalidOptions(t *testing.T) {
	for name, opt := range map[string]Option{
		"base url":      WithBaseURL("ftp://x"),
		"header name":   WithHeader("Bad Name", "v"),
		"header value":  WithHeader("X-Ok", "a\nb"),
		"retries":       WithMaxRetries(-1),
		"http client":   WithHTTPClient(nil),
		"api key chars": WithAPIKey("sk\n1"),
	} {
		_, err := NewClient(WithAPIKey("sk"), WithBaseURL("http://x"), opt)
		if !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestSendsDefaultAndCustomHeaders(t *testing.T) {
	s := newServer(t, respond(200, `[]`))
	client := newTestClient(t, s, WithHeader("X-Team", "a"))
	if _, err := client.Browsers.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := s.calls()[0].header
	for name, want := range map[string]string{
		"Authorization": "Bearer sk-1",
		"Accept":        "application/json",
		"User-Agent":    "remotebrowser-go/" + Version,
		"X-Team":        "a",
	} {
		if got := h.Get(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestWithOptionsLeavesOriginal(t *testing.T) {
	s := newServer(t, respond(200, `[]`))
	client := newTestClient(t, s)
	copied, err := client.WithOptions(WithHeader("X-Request-Id", "42"), WithMaxRetries(0), WithTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_, _ = copied.Browsers.List(ctx)
	_, _ = client.Browsers.List(ctx)
	calls := s.calls()
	if calls[0].header.Get("X-Request-Id") != "42" || calls[1].header.Get("X-Request-Id") != "" {
		t.Fatalf("headers: %v / %v", calls[0].header, calls[1].header)
	}
	if client.MaxRetries() != DefaultMaxRetries || copied.MaxRetries() != 0 || copied.Timeout() != time.Second {
		t.Fatal("options leaked into the original client")
	}
}

func TestBaseURLWithPath(t *testing.T) {
	s := newServer(t, respond(200, `[]`))
	client, err := NewClient(WithAPIKey("sk"), WithBaseURL(s.URL+"/proxy/"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = client.Browsers.List(context.Background())
	if got := s.calls()[0].path; got != "/proxy/api/v1/browsers" {
		t.Fatalf("got %q", got)
	}
}

func TestErrorStatuses(t *testing.T) {
	cases := map[int]error{
		400: ErrBadRequest, 401: ErrAuthentication, 403: ErrPermissionDenied, 404: ErrNotFound,
		409: ErrConflict, 422: ErrUnprocessableEntity, 429: ErrRateLimit, 500: ErrInternalServer, 503: ErrInternalServer,
	}
	for status, want := range cases {
		s := newServer(t, respond(status, `{"error":"nope"}`))
		_, err := newTestClient(t, s, WithMaxRetries(0)).Browsers.List(context.Background())
		var apiErr *APIError
		if !errors.Is(err, want) || !errors.As(err, &apiErr) || apiErr.StatusCode != status {
			t.Errorf("%d: got %v", status, err)
		}
	}

	s := newServer(t, respond(418, ""))
	_, err := newTestClient(t, s).Browsers.List(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || errors.Is(err, ErrBadRequest) || apiErr.Body != nil {
		t.Fatalf("got %v", err)
	}
}

func TestAPIErrorMessage(t *testing.T) {
	cases := []struct {
		body any
		want string
	}{
		{nil, "remotebrowser: 409 status code (no body)"},
		{"plain text", "remotebrowser: 409 plain text"},
		{map[string]any{"error": "Browser is suspended"}, "remotebrowser: 409 Browser is suspended"},
		{map[string]any{"error": "", "message": "msg"}, "remotebrowser: 409 msg"},
		{map[string]any{"status": "running"}, `remotebrowser: 409 {"status":"running"}`},
	}
	for _, c := range cases {
		if got := (&APIError{StatusCode: 409, Body: c.body}).Error(); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestAPIErrorMessageShortensLongBody(t *testing.T) {
	page := "<!doctype html>\n<html>\n  <head>" + strings.Repeat("é", 300) + "</head>\n</html>"
	err := &APIError{StatusCode: 404, Body: page}
	msg := err.Error()
	want := "remotebrowser: 404 <!doctype html> <html> <head>" + strings.Repeat("é", 200-len([]rune("<!doctype html> <html> <head>"))) + "…"
	if msg != want {
		t.Fatalf("got %q", msg)
	}
	if err.Body != page {
		t.Fatal("the body must stay complete")
	}
}

func TestErrorBodyIsParsed(t *testing.T) {
	s := newServer(t, respond(409, `{"status":"suspended"}`))
	_, err := newTestClient(t, s).Browsers.Resume(context.Background(), "B1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatal(err)
	}
	if apiErr.Body.(map[string]any)["status"] != "suspended" {
		t.Fatalf("got %v", apiErr.Body)
	}
	if len(s.calls()) != 1 {
		t.Fatal("409 must not be retried")
	}
}

func TestRetriesThenSucceeds(t *testing.T) {
	attempts := 0
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			respond(503, "", "Retry-After", "0")(w, r)
			return
		}
		respond(200, `["B1"]`)(w, r)
	})
	ids, err := newTestClient(t, s).Browsers.List(context.Background())
	if err != nil || len(ids) != 1 || attempts != 3 {
		t.Fatalf("got %v %v after %d attempts", ids, err, attempts)
	}
}

func TestStopsAfterMaxRetries(t *testing.T) {
	s := newServer(t, respond(429, "", "Retry-After", "0"))
	_, err := newTestClient(t, s, WithMaxRetries(1)).Browsers.List(context.Background())
	if !errors.Is(err, ErrRateLimit) || len(s.calls()) != 2 {
		t.Fatalf("got %v after %d calls", err, len(s.calls()))
	}
}

func TestTimeout(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	})
	_, err := newTestClient(t, s, WithTimeout(20*time.Millisecond), WithMaxRetries(0)).
		Browsers.List(context.Background())
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
}

func TestConnectionError(t *testing.T) {
	s := newServer(t, respond(200, ""))
	s.Close()
	_, err := newTestClient(t, s, WithMaxRetries(0)).Browsers.List(context.Background())
	if !errors.Is(err, ErrConnection) {
		t.Fatalf("got %v", err)
	}
}

func TestCanceledContextIsNotRetried(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	})
	_, err := newTestClient(t, s).Browsers.List(ctx)
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrConnection) || len(s.calls()) != 1 {
		t.Fatalf("got %v after %d calls", err, len(s.calls()))
	}
}

func TestInvalidResponse(t *testing.T) {
	s := newServer(t, respond(200, `{"browser_id": 5}`))
	_, err := newTestClient(t, s).Browsers.Retrieve(context.Background(), "B1")
	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("got %v", err)
	}
}

func TestBackoffDoublesUpTo8SecondsWithJitter(t *testing.T) {
	err := &APIError{StatusCode: 503, Header: http.Header{}}
	for attempt, base := range map[int]float64{0: 0.5, 1: 1, 2: 2, 3: 4, 4: 8, 10: 8, 1 << 30: 8} {
		delay := retryDelay(err, attempt).Seconds()
		if delay < base*(1-MaxJitterFraction) || delay > base {
			t.Errorf("attempt %d: %v", attempt, delay)
		}
	}
}

func TestRetryAfterUpTo60Seconds(t *testing.T) {
	withRetryAfter := func(v string) error {
		return &APIError{StatusCode: 429, Header: http.Header{"Retry-After": {v}}}
	}
	for value, want := range map[string]time.Duration{"3": 3 * time.Second, "0.5": 500 * time.Millisecond, "60": time.Minute} {
		if got := retryDelay(withRetryAfter(value), 2); got != want {
			t.Errorf("%s: got %v", value, got)
		}
	}
	for _, ignored := range []string{"61", "-1", "soon", "Wed, 21 Oct 2026 07:28:00 GMT"} {
		if got := retryDelay(withRetryAfter(ignored), 0); got > InitialRetryDelay {
			t.Errorf("%s: got %v", ignored, got)
		}
	}
}

func TestRetriesOnlyWhatCanSucceedLater(t *testing.T) {
	for _, status := range []int{408, 429, 500, 503} {
		if !shouldRetry(&APIError{StatusCode: status}) {
			t.Errorf("%d should be retried", status)
		}
	}
	for _, status := range []int{400, 404, 409, 422} {
		if shouldRetry(&APIError{StatusCode: status}) {
			t.Errorf("%d should not be retried", status)
		}
	}
	if !shouldRetry(ErrConnection) || !shouldRetry(ErrTimeout) || shouldRetry(ErrMissingConfig) {
		t.Error("wrong retry decision for a transport error")
	}
}
