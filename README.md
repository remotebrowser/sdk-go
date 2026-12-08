# Remote Browser Go SDK

Go client for the [Remote Browser REST API](https://remotebrowser.ai/api/).

It uses only the Go standard library, so it has no dependencies. It needs Go 1.25 or later.

## Installation

```bash
go get github.com/remotebrowser/sdk-go
```

## Usage

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	remotebrowser "github.com/remotebrowser/sdk-go"
)

func main() {
	ctx := context.Background()
	client, err := remotebrowser.NewClient(
		remotebrowser.WithAPIKey(os.Getenv("REMOTEBROWSER_API_KEY")), // default, can be omitted
		remotebrowser.WithBaseURL(os.Getenv("REMOTEBROWSER_URL")),    // default, can be omitted
	)
	if err != nil {
		log.Fatal(err)
	}

	created, err := client.Browsers.Create(ctx, &remotebrowser.CreateParams{
		OS:      "ubuntu-26.04",
		Browser: "chrome",
	})
	if err != nil {
		log.Fatal(err)
	}
	browser, err := client.Browsers.Retrieve(ctx, created.BrowserID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(browser.Status) // starting, running, ...
}
```

`remotebrowser.NewClient()` with no options reads both environment variables and uses the defaults for the rest.

Responses are typed structs, such as `Browser`, `BrowserStatusResponse`, and `BrowserConfig`. See [`examples/quickstart`](examples/quickstart/main.go) for a full run: launch, wait until running, terminate.

### Connect with Playwright

With [playwright-go](https://github.com/mxschmitt/playwright-go). The browser runs remotely, so you need only the Playwright driver, not local browsers:

```bash
go run github.com/mxschmitt/playwright-go/cmd/playwright --version
```

```go
pw, err := playwright.Run()
cdpURL, err := client.Browsers.ConnectURL(browserID)
browser, err := pw.Chromium.ConnectOverCDP(cdpURL, playwright.BrowserTypeConnectOverCDPOptions{
	Headers: client.AuthHeaders(),
})
page, err := browser.Contexts()[0].NewPage()
_, err = page.Goto("https://example.com")
title, err := page.Title()
fmt.Println(title)
page.Close()
```

See [`examples/cdp`](examples/cdp/main.go) for a full run. It is its own Go module, so the SDK does not depend on Playwright.

## API

Every method takes a `context.Context` first, except `ConnectURL` and `AuthHeaders`.

| Method                                           | Endpoint                                                                     |
| ------------------------------------------------ | ---------------------------------------------------------------------------- |
| `client.Browsers.Create(ctx, params)`            | `POST /api/v1/browsers`                                                      |
| `client.Browsers.List(ctx)`                      | `GET /api/v1/browsers`                                                       |
| `client.Browsers.Retrieve(ctx, id)`              | `GET /api/v1/browsers/{id}`                                                  |
| `client.Browsers.Delete(ctx, id)`                | `DELETE /api/v1/browsers/{id}`                                               |
| `client.Browsers.Suspend(ctx, id)`               | `POST /api/v1/browsers/{id}/suspend`                                         |
| `client.Browsers.Resume(ctx, id)`                | `POST /api/v1/browsers/{id}/resume`                                          |
| `client.Browsers.Config.Retrieve(ctx, id)`       | `GET /api/v1/browsers/{id}/config`                                           |
| `client.Browsers.Config.SetProxy(ctx, id, url)`  | `PATCH /api/v1/browsers/{id}/config`                                         |
| `client.Browsers.Config.RemoveProxy(ctx, id)`    | `PATCH /api/v1/browsers/{id}/config`                                         |
| `client.Browsers.ConnectURL(id)`                 | WebSocket URL for [CDP](https://chromedevtools.github.io/devtools-protocol/) |
| `client.AuthHeaders()`                           | The `Authorization` header for CDP                                           |
| `client.Request(ctx, method, path, body, out)`   | Any other endpoint                                                           |

`CreateParams` fields left as their zero value take the server's default:

| Field                | Values                                                        | Default             |
| -------------------- | ------------------------------------------------------------- | ------------------- |
| `Name`               | 1 to 80 characters                                            | a random name       |
| `Description`        | up to 140 characters                                          | empty               |
| `OS`                 | `debian-13`, `ubuntu-26.04`, `fedora-44`                      | `debian-13`         |
| `Browser`            | `chromium`, `chrome`                                          | `chromium`          |
| `ScreenResolution`   | `full-hd`, `wuxga`, `qhd`, `4k`                               | `full-hd`           |
| `ScreenScalePercent` | 100, 125, 150, 175, 200                                       | 150                 |
| `WebGL`              | `remotebrowser.Bool(false)` to turn off the slow CPU WebGL    | on                  |
| `Fonts`              | `-Name` items that hide fonts, such as `-FreeMono,-Hack`      | every font visible  |
| `Proxy`              | an `http://`, `socks4://` or `socks5://` URL                  | direct connection   |

The proxy is the only setting that can change later. `Config.RemoveProxy` makes the browser connect directly again. Changing it ends all open connections of the browser.

`Browser.CreationTimestampMillis` is the launch time in milliseconds since the Unix epoch, or nil for an old browser.

To change the timeout, the retries, or the headers for some calls, use `WithOptions`. It returns a copy of the client and leaves the original as it is:

```go
fast, err := client.WithOptions(
	remotebrowser.WithTimeout(5*time.Second),
	remotebrowser.WithMaxRetries(0),
	remotebrowser.WithHeader("X-Request-Id", "42"),
)
ids, err := fast.Browsers.List(ctx)
```

## Handling errors

An error status gives an `*APIError`, which has `StatusCode`, `Body` (the parsed response body), and `Header`. Get it with `errors.As`. Check the kind of error with `errors.Is`:

```go
_, err := client.Browsers.Resume(ctx, browserID)
var apiErr *remotebrowser.APIError
switch {
case err == nil:
	fmt.Println("Resumed")
case errors.Is(err, remotebrowser.ErrConflict) && errors.As(err, &apiErr):
	fmt.Println("Browser is", apiErr.Body.(map[string]any)["status"])
default:
	return err
}
```

| Status code | Error                    |
| ----------- | ------------------------ |
| 400         | `ErrBadRequest`          |
| 401         | `ErrAuthentication`      |
| 403         | `ErrPermissionDenied`    |
| 404         | `ErrNotFound`            |
| 409         | `ErrConflict`            |
| 422         | `ErrUnprocessableEntity` |
| 429         | `ErrRateLimit`           |
| >=500       | `ErrInternalServer`      |
| Other       | `*APIError` only         |
| N/A         | `ErrConnection`          |

A timeout gives `ErrTimeout`. A missing API key or base URL gives `ErrMissingConfig`. An empty browser id, or a header name or value that is not valid, gives `ErrInvalidArgument`. A success response with a body that does not match the API gives `ErrInvalidResponse`. When your own context is canceled or reaches its deadline, you get the context's error, and the call is not retried.

## Retries and timeouts

Connection errors, timeouts, 408, 429, and 5xx responses are retried 2 times by default, with exponential backoff. The `Retry-After` header is respected. 409 is not retried because it means the browser is in the wrong state.

Each request times out after 60 seconds without a response by default.

```go
client, err := remotebrowser.NewClient(
	remotebrowser.WithMaxRetries(0),
	remotebrowser.WithTimeout(20*time.Second),
)
```

## Development

The tests use a mock HTTP server, so they need no API key:

```bash
go test -race ./...
go vet ./...
gofmt -l .
```

The end-to-end test launches real browsers. It runs only with the `e2e` build tag, with `REMOTEBROWSER_API_KEY` and `REMOTEBROWSER_URL` set:

```bash
go test -tags e2e -run E2E -v ./...
go run ./examples/quickstart
cd examples/cdp && go run .
```

## License

MIT
