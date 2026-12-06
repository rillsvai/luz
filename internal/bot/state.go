package bot

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"time"

	"github.com/rillsvai/luz/internal/loe"
)

// dateKey is the date key layout in state.Chats; ISO dates sort as strings.
const dateKey = "2006-01-02"

// groups maps group → date → last announced Schedule.Summary.
type groups = map[string]map[string]string

type state struct {
	Chats map[string]groups `json:"chats"`
	// FormatError is set while the API cannot be parsed, so the chats are
	// alerted only once.
	FormatError bool `json:"format_error,omitzero"`
}

type change struct {
	Schedule loe.Schedule
	Updated  bool // a different schedule for this chat, group and date was announced before
}

// loadState yields an empty state for a missing file.
func loadState(path string) (*state, error) {
	st := &state{}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("read state: %w", err)
	default:
		if err := json.Unmarshal(data, st); err != nil {
			return nil, fmt.Errorf("parse state %s: %w", path, err)
		}
	}
	if st.Chats == nil {
		st.Chats = map[string]groups{}
	}
	return st, nil
}

// save writes the state atomically, so a crash never leaves a broken file.
func (st *state) save(path string) error {
	data, err := json.Marshal(st, jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	return nil
}

// changed returns the schedules for today or later that differ from what was
// last announced to chat, in input order.
func (st *state) changed(chat string, schedules []loe.Schedule, today time.Time) []change {
	var changes []change
	for _, s := range schedules {
		if s.Date.Before(today) {
			continue
		}
		date := s.Date.Format(dateKey)
		if prev, ok := st.Chats[chat][s.Group][date]; !ok || prev != s.Summary() {
			changes = append(changes, change{Schedule: s, Updated: ok})
		}
	}
	return changes
}

func (st *state) record(chat string, s loe.Schedule) {
	if st.Chats[chat] == nil {
		st.Chats[chat] = groups{}
	}
	if st.Chats[chat][s.Group] == nil {
		st.Chats[chat][s.Group] = map[string]string{}
	}
	st.Chats[chat][s.Group][s.Date.Format(dateKey)] = s.Summary()
}

func (st *state) prune(today time.Time) {
	cutoff := today.Format(dateKey)
	for _, g := range st.Chats {
		for _, dates := range g {
			maps.DeleteFunc(dates, func(date, _ string) bool { return date < cutoff })
		}
		maps.DeleteFunc(g, func(_ string, dates map[string]string) bool { return len(dates) == 0 })
	}
	maps.DeleteFunc(st.Chats, func(_ string, g groups) bool { return len(g) == 0 })
}
