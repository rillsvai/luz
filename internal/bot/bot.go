// Package bot runs one check of the outage schedules and announces what
// changed since the previous run.
package bot

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/rillsvai/luz/internal/loe"
)

// Group is a Lvivoblenergo outage group and the name shown in messages.
type Group struct {
	ID   string // as in the schedule, e.g. "1.1"
	Name string
}

// Sender delivers a message to the chat.
type Sender interface {
	Send(ctx context.Context, text string) error
}

// Config holds everything a run needs.
type Config struct {
	Client    *http.Client
	APIURL    string
	Groups    []Group // messages list groups in this order
	Sender    Sender
	StatePath string
	Persist   bool // save state after the run (false for dry runs)
}

// Run performs one check: fetch, compare with the saved state, announce
// changes and, if cfg.Persist is set, save the state.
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
		// A format change is announced once, then only logged.
		if errors.Is(err, loe.ErrFormat) && !st.FormatError {
			if sendErr := cfg.Sender.Send(ctx, msgFormatError); sendErr != nil {
				return errors.Join(err, sendErr)
			}
			st.FormatError = true
		}
		return err
	}

	st.FormatError = false // parsing works again; alert on the next breakage

	for _, day := range groupByDate(st.changed(schedules, today)) {
		if err := cfg.Sender.Send(ctx, formatChanges(day, names, today)); err != nil {
			return err // not recorded, so it is retried next run
		}
		for _, c := range day {
			st.record(c.Schedule)
		}
	}
	st.prune(today)
	return nil
}
