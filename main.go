// Command luz notifies a Telegram group about Lvivoblenergo power outage
// schedules for one group.
//
// Step 1: fetch and print the schedule. Telegram and state come next.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"
)

const group = "1.1"

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "luz:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	pages, err := FetchSchedules(ctx, http.DefaultClient, scheduleURL)
	if err != nil {
		return err
	}
	for _, page := range pages {
		s, err := ParseSchedule(page, group)
		if err != nil {
			return err
		}
		fmt.Printf("%s група %s: %s\n", s.Date.Format("02.01.2006"), group, s.Summary())
	}
	return nil
}
