package remotebrowser

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestEachMethodMapsToItsEndpoint(t *testing.T) {
	routes := map[string]string{
		"POST /api/v1/browsers":            `{"browser_id":"B1","status":"starting"}`,
		"GET /api/v1/browsers":             `["B1"]`,
		"GET /api/v1/browsers/B1":          `{"browser_id":"B1","status":"running","description":"","os":"debian-13","creation_timestamp":1793750400000}`,
		"DELETE /api/v1/browsers/B1":       `{"browser_id":"B1","status":"terminated"}`,
		"POST /api/v1/browsers/B1/suspend": `{"browser_id":"B1","status":"suspended"}`,
		"POST /api/v1/browsers/B1/resume":  `{"browser_id":"B1","status":"running"}`,
		"GET /api/v1/browsers/B1/config":   `{"browser_id":"B1","proxy":null}`,
		"PATCH /api/v1/browsers/B1/config": `{"browser_id":"B1","proxy":"http://p:****@proxy:8080"}`,
	}
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			respond(404, "")(w, r)
			return
		}
		respond(200, body)(w, r)
	})
	ctx := context.Background()
	b := newTestClient(t, s).Browsers

	created, err := b.Create(ctx, nil)
	check(t, err, created.Status == StatusStarting)
	ids, err := b.List(ctx)
	check(t, err, len(ids) == 1 && ids[0] == "B1")
	browser, err := b.Retrieve(ctx, "B1")
	check(t, err, browser.OS == "debian-13" && *browser.CreationTimestampMillis == 1793750400000)
	deleted, err := b.Delete(ctx, "B1")
	check(t, err, deleted.Status == StatusTerminated)
	suspended, err := b.Suspend(ctx, "B1")
	check(t, err, suspended.Status == StatusSuspended)
	resumed, err := b.Resume(ctx, "B1")
	check(t, err, resumed.Status == StatusRunning)
	config, err := b.Config.Retrieve(ctx, "B1")
	check(t, err, config.Proxy == nil)
	updated, err := b.Config.SetProxy(ctx, "B1", "http://p:secret@proxy:8080")
	check(t, err, *updated.Proxy == "http://p:****@proxy:8080")

	if got := len(s.calls()); got != len(routes) {
		t.Fatalf("got %d calls", got)
	}
}

func check(t *testing.T, err error, ok bool) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("unexpected response")
	}
}

func TestCreateSendsOnlySetFields(t *testing.T) {
	s := newServer(t, respond(200, `{"browser_id":"B1","status":"starting"}`))
	b := newTestClient(t, s).Browsers
	ctx := context.Background()
	_, _ = b.Create(ctx, &CreateParams{})
	_, _ = b.Create(ctx, &CreateParams{OS: "ubuntu-26.04", ScreenScalePercent: 200, WebGL: Bool(false)})
	calls := s.calls()
	if calls[0].body != `{}` {
		t.Errorf("got %s", calls[0].body)
	}
	if want := `{"os":"ubuntu-26.04","screen_scale":200,"webgl":false}`; calls[1].body != want {
		t.Errorf("got %s", calls[1].body)
	}
	if calls[1].header.Get("Content-Type") != "application/json" {
		t.Error("missing Content-Type")
	}
}

func TestRemoveProxySendsNull(t *testing.T) {
	s := newServer(t, respond(200, `{"browser_id":"B1","proxy":null}`))
	b := newTestClient(t, s).Browsers
	_, _ = b.Config.RemoveProxy(context.Background(), "B1")
	_, _ = b.Config.SetProxy(context.Background(), "B1", "socks5://proxy:1080")
	calls := s.calls()
	if calls[0].body != `{"proxy":null}` || calls[1].body != `{"proxy":"socks5://proxy:1080"}` {
		t.Fatalf("got %s / %s", calls[0].body, calls[1].body)
	}
}

func TestBrowserIDIsEscaped(t *testing.T) {
	s := newServer(t, respond(200, `{"browser_id":"x","status":"running"}`))
	_, _ = newTestClient(t, s).Browsers.Retrieve(context.Background(), "a/b c:d")
	if got := s.calls()[0].path; got != "/api/v1/browsers/a%2Fb%20c%3Ad" {
		t.Fatalf("got %q", got)
	}
}

func TestEmptyBrowserIDIsRejected(t *testing.T) {
	s := newServer(t, respond(200, ""))
	b := newTestClient(t, s).Browsers
	ctx := context.Background()
	_, err1 := b.Retrieve(ctx, "")
	_, err2 := b.Delete(ctx, "")
	_, err3 := b.Config.RemoveProxy(ctx, "")
	_, err5 := b.Config.SetProxy(ctx, "B1", "")
	_, err4 := b.ConnectURL("")
	for _, err := range []error{err1, err2, err3, err4, err5} {
		if !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("got %v", err)
		}
	}
	if len(s.calls()) != 0 {
		t.Fatal("no request should be sent")
	}
}

func TestConnectURL(t *testing.T) {
	for base, want := range map[string]string{
		"https://api.example.com":       "wss://api.example.com/api/v1/browsers/B1/cdp",
		"http://localhost:8080/prefix/": "ws://localhost:8080/prefix/api/v1/browsers/B1/cdp",
	} {
		client, err := NewClient(WithAPIKey("sk"), WithBaseURL(base))
		if err != nil {
			t.Fatal(err)
		}
		got, err := client.Browsers.ConnectURL("B1")
		if err != nil || got != want {
			t.Errorf("%s: got %q %v", base, got, err)
		}
		if client.AuthHeaders()["Authorization"] != "Bearer sk" {
			t.Error("wrong auth headers")
		}
	}
}
