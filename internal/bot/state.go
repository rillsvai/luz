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

// dateKey is the date key layout in State.Groups; ISO dates sort as strings.
const dateKey = "2006-01-02"

// state is what the bot remembers between runs (stored in state.json).
type state struct {
	// Groups maps group → date → last announced Schedule.Summary.
	Groups map[string]map[string]string `json:"groups"`
	// FormatError is set while the API cannot be parsed, so the group chat
	// is alerted only once.
	FormatError bool `json:"format_error,omitzero"`
}

// change is a schedule that must be announced.
type change struct {
	Schedule loe.Schedule
	Updated  bool // a different schedule for this group and date was announced before
}

// loadState reads the state file. A missing file yields an empty state.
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
	if st.Groups == nil {
		st.Groups = map[string]map[string]string{}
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
// last announced, in input order.
func (st *state) changed(schedules []loe.Schedule, today time.Time) []change {
	var changes []change
	for _, s := range schedules {
		if s.Date.Before(today) {
			continue
		}
		date := s.Date.Format(dateKey)
		if prev, ok := st.Groups[s.Group][date]; !ok || prev != s.Summary() {
			changes = append(changes, change{Schedule: s, Updated: ok})
		}
	}
	return changes
}

// record marks s as announced.
func (st *state) record(s loe.Schedule) {
	if st.Groups[s.Group] == nil {
		st.Groups[s.Group] = map[string]string{}
	}
	st.Groups[s.Group][s.Date.Format(dateKey)] = s.Summary()
}

// prune forgets dates before today and groups left without dates.
func (st *state) prune(today time.Time) {
	cutoff := today.Format(dateKey)
	for _, dates := range st.Groups {
		maps.DeleteFunc(dates, func(date, _ string) bool { return date < cutoff })
	}
	maps.DeleteFunc(st.Groups, func(_ string, dates map[string]string) bool { return len(dates) == 0 })
}
