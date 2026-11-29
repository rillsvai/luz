// Command luz notifies a Telegram chat when Lvivoblenergo publishes or
// changes the power outage schedule for the configured groups.
//
// Each run fetches the schedule once, announces what changed since the last
// run and exits; schedule it with cron or GitHub Actions.
//
// Configuration comes from the environment:
//
//	TELEGRAM_TOKEN    bot token from @BotFather
//	TELEGRAM_CHAT_ID  target chat id (negative number for groups)
//
// Usage:
//
//	luz           check the schedule and notify the chat
//	luz -dry-run  print the messages instead of sending them; state is not saved
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rillsvai/luz/internal/bot"
	"github.com/rillsvai/luz/internal/loe"
	"github.com/rillsvai/luz/internal/telegram"
)

// groups to watch; messages list them in this order.
var groups = []bot.Group{
	{ID: "1.1", Name: "Малиняки"},
	{ID: "2.1", Name: "Муроване"},
}

// stdoutSender prints messages instead of sending them (for -dry-run).
type stdoutSender struct{}

func (stdoutSender) Send(_ context.Context, text string) error {
	fmt.Printf("%s\n\n", text)
	return nil
}

func main() {
	dryRun := flag.Bool("dry-run", false, "print messages instead of sending them; do not save state")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := run(ctx, *dryRun); err != nil {
		fmt.Fprintln(os.Stderr, "luz:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dryRun bool) error {
	cfg := bot.Config{
		Client:    http.DefaultClient,
		APIURL:    loe.URL,
		Groups:    groups,
		StatePath: "state.json",
	}
	if dryRun {
		cfg.Sender = stdoutSender{}
		return bot.Run(ctx, cfg, time.Now())
	}

	token, chatID := os.Getenv("TELEGRAM_TOKEN"), os.Getenv("TELEGRAM_CHAT_ID")
	if token == "" || chatID == "" {
		return errors.New("TELEGRAM_TOKEN and TELEGRAM_CHAT_ID must be set")
	}
	cfg.Sender = telegram.New(http.DefaultClient, token, chatID)
	cfg.Persist = true
	return bot.Run(ctx, cfg, time.Now())
}
