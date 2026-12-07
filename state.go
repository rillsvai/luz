package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// announced maps chat → group → last announced outages (empty: power all day).
type announced = map[string]map[string][]outage

type state struct {
	Days map[string]announced `json:"days"` // by date
	// FormatError is set while the API cannot be parsed, so the chats are
	// alerted only once.
	FormatError bool `json:"format_error,omitzero"`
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
	return st, nil
}

// save writes the state atomically, so a crash never leaves a broken file.
func (st *state) save(path string) error {
	// Deterministic sorts map keys, so an unchanged state is never recommitted.
	data, err := json.Marshal(st, json.Deterministic(true), jsontext.WithIndent("  "))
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
