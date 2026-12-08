package remotebrowser_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	remotebrowser "github.com/remotebrowser/sdk-go"
)

func Example() {
	ctx := context.Background()
	client, err := remotebrowser.NewClient()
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
	fmt.Println(browser.Status)
}

func ExampleClient_WithOptions() {
	ctx := context.Background()
	client, err := remotebrowser.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	fast, err := client.WithOptions(
		remotebrowser.WithTimeout(5*time.Second),
		remotebrowser.WithMaxRetries(0),
		remotebrowser.WithHeader("X-Request-Id", "42"),
	)
	if err != nil {
		log.Fatal(err)
	}
	ids, err := fast.Browsers.List(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ids)
}

func ExampleAPIError() {
	ctx := context.Background()
	client, err := remotebrowser.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	_, err = client.Browsers.Resume(ctx, "B5xqk2m")
	var apiErr *remotebrowser.APIError
	switch {
	case err == nil:
		fmt.Println("Resumed")
	case errors.Is(err, remotebrowser.ErrConflict) && errors.As(err, &apiErr):
		fmt.Println("Browser is", apiErr.Body.(map[string]any)["status"])
	default:
		log.Fatal(err)
	}
}
