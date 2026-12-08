package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/mxschmitt/playwright-go"
	remotebrowser "github.com/remotebrowser/sdk-go"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	client, err := remotebrowser.NewClient()
	if err != nil {
		return err
	}
	created, err := client.Browsers.Create(ctx, &remotebrowser.CreateParams{WebGL: remotebrowser.Bool(false)})
	if err != nil {
		return err
	}
	driveErr := drive(ctx, client, created.BrowserID)
	_, err = client.Browsers.Delete(ctx, created.BrowserID)
	return errors.Join(driveErr, err)
}

func drive(ctx context.Context, client *remotebrowser.Client, browserID string) error {
	started := time.Now()
	for {
		browser, err := client.Browsers.Retrieve(ctx, browserID)
		if err != nil {
			return err
		}
		if browser.Status == remotebrowser.StatusRunning {
			break
		}
		if time.Since(started) > 3*time.Minute {
			return errors.New("the browser did not start")
		}
		time.Sleep(2 * time.Second)
	}

	pw, err := playwright.Run()
	if err != nil {
		return err
	}
	defer pw.Stop()
	cdpURL, err := client.Browsers.ConnectURL(browserID)
	if err != nil {
		return err
	}
	browser, err := pw.Chromium.ConnectOverCDP(cdpURL, playwright.BrowserTypeConnectOverCDPOptions{
		Headers: client.AuthHeaders(),
	})
	if err != nil {
		return err
	}
	page, err := browser.Contexts()[0].NewPage()
	if err != nil {
		return err
	}
	if _, err := page.Goto("https://example.com"); err != nil {
		return err
	}
	title, err := page.Title()
	if err != nil {
		return err
	}
	fmt.Println(title)
	return page.Close()
}
