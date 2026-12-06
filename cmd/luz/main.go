// Command luz notifies Telegram chats when Lvivoblenergo publishes or
// changes the power outage schedule for the configured groups.
//
// Each run fetches the schedule once, announces what changed since the last
// run and exits; schedule it with cron or GitHub Actions.
//
// The bot token comes from TELEGRAM_TOKEN (from @BotFather).
//
// Usage:
//
//	luz           check the schedule and notify the chats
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

var groups = []bot.Group{
	{ID: "1.1", Name: "Малиняки"},
	{ID: "2.1", Name: "Муроване"},
}

var chats = []bot.Chat{
	{ID: "-4680889339", Groups: []string{"1.1", "2.1"}}, // amigos
	{ID: "-4918514634", Groups: []string{"1.1"}},
}

type stdoutSender struct{}

func (stdoutSender) Send(_ context.Context, chatID, text string) error {
	fmt.Printf("→ %s\n%s\n\n", chatID, text)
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
		Chats:     chats,
		StatePath: "state.json",
	}
	if dryRun {
		cfg.Sender = stdoutSender{}
		return bot.Run(ctx, cfg, time.Now())
	}

	token := os.Getenv("TELEGRAM_TOKEN")
	if token == "" {
		return errors.New("TELEGRAM_TOKEN must be set")
	}
	cfg.Sender = telegram.New(http.DefaultClient, token)
	cfg.Persist = true
	return bot.Run(ctx, cfg, time.Now())
}
