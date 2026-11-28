// Command luz notifies a Telegram chat when Lvivoblenergo publishes or
// changes the power outage schedule for the configured groups.
//
// Each run fetches the schedule once, announces what changed since the last
// run and exits; schedule it with cron or GitHub Actions.
//
// Configuration comes from the environment:
//
//	TELEGRAM_TOKEN    bot token from @BotFather
//	TELEGRAM_CHAT_ID  target group id (negative number)
//	STATE_FILE        where to remember announced schedules (default state.json)
//
// Usage:
//
//	luz           check the schedule and notify the group
//	luz -dry-run  print the messages instead of sending them; state is not saved
//	luz -hello    send a test message to the group
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// Group is a Lvivoblenergo outage group and the name shown in messages.
type Group struct {
	ID   string // as in the schedule, e.g. "1.1"
	Name string
}

// groups to watch; messages list them in this order.
var groups = []Group{
	{ID: "1.1", Name: "Малиняки"},
	{ID: "2.1", Name: "Муроване"},
}

// sender delivers a message to the group.
type sender interface {
	Send(ctx context.Context, text string) error
}

// stdoutSender prints messages instead of sending them (for -dry-run).
type stdoutSender struct{}

func (stdoutSender) Send(_ context.Context, text string) error {
	fmt.Printf("%s\n\n", text)
	return nil
}

func main() {
	dryRun := flag.Bool("dry-run", false, "print messages instead of sending them; do not save state")
	hello := flag.Bool("hello", false, "send a test message to the Telegram group")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := mainErr(ctx, *dryRun, *hello); err != nil {
		fmt.Fprintln(os.Stderr, "luz:", err)
		os.Exit(1)
	}
}

func mainErr(ctx context.Context, dryRun, hello bool) error {
	statePath := cmp.Or(os.Getenv("STATE_FILE"), "state.json")
	if dryRun {
		return run(ctx, http.DefaultClient, scheduleURL, stdoutSender{}, statePath, time.Now(), false)
	}

	token, chatID := os.Getenv("TELEGRAM_TOKEN"), os.Getenv("TELEGRAM_CHAT_ID")
	if token == "" || chatID == "" {
		return errors.New("TELEGRAM_TOKEN and TELEGRAM_CHAT_ID must be set")
	}
	tg := NewTelegram(http.DefaultClient, token, chatID)
	if hello {
		names := make([]string, len(groups))
		for i, g := range groups {
			names[i] = g.Name
		}
		return tg.Send(ctx, "Привіт! Я бот «Світло Малиняки» 💡\nПовідомлятиму про графік відключень: "+strings.Join(names, ", ")+".")
	}
	return run(ctx, http.DefaultClient, scheduleURL, tg, statePath, time.Now(), true)
}

// run performs one check: fetch, compare with the saved state, announce
// changes and, if persist is set, save the state.
func run(ctx context.Context, client *http.Client, apiURL string, out sender, statePath string, now time.Time, persist bool) (err error) {
	st, err := LoadState(statePath)
	if err != nil {
		return err
	}
	if persist {
		defer func() { err = errors.Join(err, st.Save(statePath)) }()
	}
	today := startOfDay(now)

	ids := make([]string, len(groups))
	names := make(map[string]string, len(groups))
	for i, g := range groups {
		ids[i] = g.ID
		names[g.ID] = g.Name
	}

	schedules, err := FetchGroupSchedules(ctx, client, apiURL, ids...)
	if err != nil {
		// Transient failures (network, 5xx) are retried silently next run.
		// A format change is announced once, then only logged.
		if IsFormatError(err) && !st.FormatError {
			if sendErr := out.Send(ctx, msgFormatError); sendErr != nil {
				return errors.Join(err, sendErr)
			}
			st.FormatError = true
		}
		return err
	}

	if st.FormatError {
		if err := out.Send(ctx, msgFormatFixed); err != nil {
			return err
		}
		st.FormatError = false
	}

	for _, day := range GroupByDate(st.Changed(schedules, today)) {
		if err := out.Send(ctx, FormatChanges(day, names, today)); err != nil {
			return err // not recorded, so it is retried next run
		}
		for _, c := range day {
			st.Record(c.Schedule)
		}
	}
	st.Prune(today)
	return nil
}
