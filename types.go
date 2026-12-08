package remotebrowser

type BrowserStatus string

const (
	StatusStarting   BrowserStatus = "starting"
	StatusRunning    BrowserStatus = "running"
	StatusSuspended  BrowserStatus = "suspended"
	StatusError      BrowserStatus = "error"
	StatusTerminated BrowserStatus = "terminated"
)

type BrowserStatusResponse struct {
	BrowserID string        `json:"browser_id"`
	Status    BrowserStatus `json:"status"`
}

type Browser struct {
	BrowserID               string        `json:"browser_id"`
	Status                  BrowserStatus `json:"status"`
	Description             string        `json:"description"`
	OS                      string        `json:"os"`
	CreationTimestampMillis *int64        `json:"creation_timestamp"`
}

type BrowserConfig struct {
	BrowserID string  `json:"browser_id"`
	Proxy     *string `json:"proxy"`
}

type CreateParams struct {
	Name               string `json:"name,omitempty"`
	Description        string `json:"description,omitempty"`
	OS                 string `json:"os,omitempty"`
	Browser            string `json:"browser,omitempty"`
	ScreenResolution   string `json:"screen_resolution,omitempty"`
	ScreenScalePercent int    `json:"screen_scale,omitempty"`
	WebGL              *bool  `json:"webgl,omitempty"`
	Fonts              string `json:"fonts,omitempty"`
	Proxy              string `json:"proxy,omitempty"`
}

func Bool(v bool) *bool {
	return &v
}
