package remotebrowser

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

const browsersPath = "/api/v1/browsers"

type BrowsersService struct {
	client *Client
	Config *ConfigService
}

func (s *BrowsersService) Create(ctx context.Context, params *CreateParams) (*BrowserStatusResponse, error) {
	if params == nil {
		params = &CreateParams{}
	}
	var out BrowserStatusResponse
	if err := s.client.Request(ctx, http.MethodPost, browsersPath, params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *BrowsersService) List(ctx context.Context) ([]string, error) {
	var out []string
	if err := s.client.Request(ctx, http.MethodGet, browsersPath, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *BrowsersService) Retrieve(ctx context.Context, browserID string) (*Browser, error) {
	path, err := browserPath(browserID, "")
	if err != nil {
		return nil, err
	}
	var out Browser
	if err := s.client.Request(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *BrowsersService) Delete(ctx context.Context, browserID string) (*BrowserStatusResponse, error) {
	return s.statusCall(ctx, http.MethodDelete, browserID, "")
}

func (s *BrowsersService) Suspend(ctx context.Context, browserID string) (*BrowserStatusResponse, error) {
	return s.statusCall(ctx, http.MethodPost, browserID, "/suspend")
}

func (s *BrowsersService) Resume(ctx context.Context, browserID string) (*BrowserStatusResponse, error) {
	return s.statusCall(ctx, http.MethodPost, browserID, "/resume")
}

func (s *BrowsersService) statusCall(ctx context.Context, method, browserID, suffix string) (*BrowserStatusResponse, error) {
	path, err := browserPath(browserID, suffix)
	if err != nil {
		return nil, err
	}
	var out BrowserStatusResponse
	if err := s.client.Request(ctx, method, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *BrowsersService) ConnectURL(browserID string) (string, error) {
	path, err := browserPath(browserID, "/cdp")
	if err != nil {
		return "", err
	}
	u := s.client.endpoint(path)
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	return u.String(), nil
}

type ConfigService struct {
	client *Client
}

func (s *ConfigService) Retrieve(ctx context.Context, browserID string) (*BrowserConfig, error) {
	path, err := browserPath(browserID, "/config")
	if err != nil {
		return nil, err
	}
	var out BrowserConfig
	if err := s.client.Request(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *ConfigService) SetProxy(ctx context.Context, browserID, proxyURL string) (*BrowserConfig, error) {
	if proxyURL == "" {
		return nil, fmt.Errorf("%w: the proxy URL is empty; use RemoveProxy to connect directly", ErrInvalidArgument)
	}
	return s.update(ctx, browserID, &proxyURL)
}

func (s *ConfigService) RemoveProxy(ctx context.Context, browserID string) (*BrowserConfig, error) {
	return s.update(ctx, browserID, nil)
}

func (s *ConfigService) update(ctx context.Context, browserID string, proxyURL *string) (*BrowserConfig, error) {
	path, err := browserPath(browserID, "/config")
	if err != nil {
		return nil, err
	}
	body := map[string]*string{"proxy": proxyURL}
	var out BrowserConfig
	if err := s.client.Request(ctx, http.MethodPatch, path, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func browserPath(browserID, suffix string) (string, error) {
	if browserID == "" {
		return "", fmt.Errorf("%w: a browser id is required", ErrInvalidArgument)
	}
	return browsersPath + "/" + percentEncodeAllButUnreserved(browserID) + suffix, nil
}

func percentEncodeAllButUnreserved(segment string) string {
	var b strings.Builder
	for i := 0; i < len(segment); i++ {
		if c := segment[i]; isUnreservedURLChar(c) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func isUnreservedURLChar(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0
}
