package main

import (
	"context"
	"fmt"
	"log"
	"time"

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
	created, err := client.Browsers.Create(ctx, &remotebrowser.CreateParams{
		Name:  "go-quickstart",
		WebGL: remotebrowser.Bool(false),
	})
	if err != nil {
		return err
	}
	browserID := created.BrowserID
	fmt.Println("Launched", browserID)

	useErr := useBrowser(ctx, client, browserID)
	deleted, err := client.Browsers.Delete(ctx, browserID)
	if err != nil {
		return err
	}
	fmt.Println(browserID, "is", deleted.Status)
	return useErr
}

func useBrowser(ctx context.Context, client *remotebrowser.Client, browserID string) error {
	started := time.Now()
	for {
		browser, err := client.Browsers.Retrieve(ctx, browserID)
		if err != nil {
			return err
		}
		if browser.Status == remotebrowser.StatusRunning {
			break
		}
		if browser.Status != remotebrowser.StatusStarting || time.Since(started) > 3*time.Minute {
			return fmt.Errorf("browser did not start: %s", browser.Status)
		}
		time.Sleep(2 * time.Second)
	}
	fmt.Printf("Running after %.1f s\n", time.Since(started).Seconds())

	cdpURL, err := client.Browsers.ConnectURL(browserID)
	if err != nil {
		return err
	}
	fmt.Println("CDP URL:", cdpURL)
	return nil
}
