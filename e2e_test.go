//go:build e2e

package remotebrowser

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func waitFor(t *testing.T, client *Client, id string, status BrowserStatus) *Browser {
	t.Helper()
	started := time.Now()
	for {
		browser, err := client.Browsers.Retrieve(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if browser.Status == status {
			return browser
		}
		if time.Since(started) > 3*time.Minute {
			t.Fatalf("still %s", browser.Status)
		}
		time.Sleep(time.Second)
	}
}

func TestE2EBrowserLifecycle(t *testing.T) {
	ctx := context.Background()
	client, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	b := client.Browsers
	created, err := b.Create(ctx, &CreateParams{
		Name:               "go-e2e",
		Description:        "Go SDK test",
		OS:                 "DEBIAN13",
		Browser:            "chromium",
		ScreenResolution:   "wuxga",
		ScreenScalePercent: 100,
		WebGL:              Bool(false),
		Fonts:              "-FreeMono,-Hack",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created.BrowserID
	t.Cleanup(func() { _, _ = b.Delete(ctx, id) })

	if ids, err := b.List(ctx); err != nil || !slices.Contains(ids, id) {
		t.Fatalf("list: %v %v", ids, err)
	}

	browser := waitFor(t, client, id, StatusRunning)
	if browser.Description != "Go SDK test" || browser.OS != "debian-13" || browser.CreationTimestampMillis == nil {
		t.Fatalf("got %+v", browser)
	}

	if config, err := b.Config.RemoveProxy(ctx, id); err != nil || config.Proxy != nil {
		t.Fatalf("update: %+v %v", config, err)
	}
	if config, err := b.Config.Retrieve(ctx, id); err != nil || config.Proxy != nil {
		t.Fatalf("config: %+v %v", config, err)
	}

	_, err = b.Resume(ctx, id)
	var apiErr *APIError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &apiErr) || apiErr.Body.(map[string]any)["status"] != "running" {
		t.Fatalf("resume a running browser: %v", err)
	}

	for _, bad := range []*CreateParams{{OS: "beos"}, {Fonts: "-Free\tMono"}} {
		if _, err := b.Create(ctx, bad); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("create %+v: %v", bad, err)
		}
	}

	if suspended, err := b.Suspend(ctx, id); err != nil || suspended.Status != StatusSuspended {
		t.Fatalf("suspend: %+v %v", suspended, err)
	}
	if _, err := b.Resume(ctx, id); err != nil {
		t.Fatal(err)
	}
	waitFor(t, client, id, StatusRunning)

	if deleted, err := b.Delete(ctx, id); err != nil || deleted.Status != StatusTerminated {
		t.Fatalf("delete: %+v %v", deleted, err)
	}
	if ids, err := b.List(ctx); err != nil || slices.Contains(ids, id) {
		t.Fatalf("list after delete: %v %v", ids, err)
	}
	if _, err := b.Delete(ctx, "Bnotthere"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown: %v", err)
	}
}

func TestE2ERejectsAWrongAPIKey(t *testing.T) {
	client, err := NewClient(WithAPIKey("sk-rb-v1-wrong"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Browsers.List(context.Background()); !errors.Is(err, ErrAuthentication) {
		t.Fatalf("got %v", err)
	}
}
