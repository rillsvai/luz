// Package bot runs one check of the outage schedules and announces what
// changed since the previous run.
package bot

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/rillsvai/luz/internal/loe"
)

type Group struct {
	ID   string // as in the schedule, e.g. "1.1"
	Name string
}

type Chat struct {
	ID     string
	Groups []string
}

type Sender interface {
	Send(ctx context.Context, chatID, text string) error
}

type Config struct {
	Client    *http.Client
	APIURL    string
	Groups    []Group // messages list groups in this order
	Chats     []Chat
	Sender    Sender
	StatePath string
	Persist   bool
}

func Run(ctx context.Context, cfg Config, now time.Time) (err error) {
	st, err := loadState(cfg.StatePath)
	if err != nil {
		return err
	}
	if cfg.Persist {
		defer func() { err = errors.Join(err, st.save(cfg.StatePath)) }()
	}
	today := startOfDay(now)

	ids := make([]string, len(cfg.Groups))
	names := make(map[string]string, len(cfg.Groups))
	for i, g := range cfg.Groups {
		ids[i] = g.ID
		names[g.ID] = g.Name
	}

	schedules, err := loe.Fetch(ctx, cfg.Client, cfg.APIURL, ids...)
	if err != nil {
		// Transient failures (network, 5xx) are retried silently next run.
		// A format change is announced once to every chat, then only logged.
		if errors.Is(err, loe.ErrFormat) && !st.FormatError {
			st.FormatError = true
			errs := []error{err}
			for _, chat := range cfg.Chats {
				errs = append(errs, cfg.Sender.Send(ctx, chat.ID, msgFormatError))
			}
			return errors.Join(errs...)
		}
		return err
	}

	st.FormatError = false // parsing works again; alert on the next breakage

	var errs []error
	for _, chat := range cfg.Chats {
		mine := slices.DeleteFunc(slices.Clone(schedules), func(s loe.Schedule) bool {
			return !slices.Contains(chat.Groups, s.Group)
		})
		for _, day := range groupByDate(st.changed(chat.ID, mine, today)) {
			if err := cfg.Sender.Send(ctx, chat.ID, formatChanges(day, names, today)); err != nil {
				errs = append(errs, err) // not recorded, so it is retried next run
				break
			}
			for _, c := range day {
				st.record(chat.ID, c.Schedule)
			}
		}
	}
	st.prune(today)
	return errors.Join(errs...)
}
