package main

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// body builds an API response with pages, plus an empty one that must be skipped.
func body(t *testing.T, pages ...string) []byte {
	t.Helper()
	items := []map[string]string{{"rawHtml": "  "}}
	for _, p := range pages {
		items = append(items, map[string]string{"rawHtml": p})
	}
	data, err := json.Marshal(map[string]any{"hydra:member": []any{map[string]any{"menuItems": items}}})
	require.NoError(t, err)
	return data
}

// TestRun simulates consecutive cron runs, sharing one state, against a
// changing API.
func TestRun(t *testing.T) {
	t.Parallel()
	st := &state{}
	for _, tt := range []struct {
		name     string
		pages    []string
		fetchErr error     // replaces the pages
		failChat string    // Telegram fails for this chat
		now      time.Time // default 29.11 10:00 in Kyiv
		wantErr  bool
		want     []string
	}{
		{
			name:  "first run tells each chat its groups in one message",
			pages: []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 11:30 до 15:00.</p>`},
			want: []string{
				"-4680889339: 📅 Графік на сьогодні, 29.11\n\n🏠 Малиняки (1.1)\n🔴 Без світла:\n• 18:00–21:00\n\n🏠 Муроване (2.1)\n🔴 Без світла:\n• 11:30–15:00",
				"-4918514634: 📅 Графік на сьогодні, 29.11\n\n🏠 Малиняки (1.1)\n🔴 Без світла:\n• 18:00–21:00\n\n🏠 Муроване (2.1)\n🔴 Без світла:\n• 11:30–15:00",
			},
		},
		{
			name:  "nothing changed",
			pages: []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 11:30 до 15:00.</p>`},
		},
		{
			name:  "tomorrow published",
			pages: []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 11:30 до 15:00.</p>`, `<p>Графік погодинних відключень на 30.11.2026</p><p>Група 1.1. Електроенергія є.</p><p>Група 2.1. Електроенергії немає з 18:00 до 21:00.</p>`},
			want: []string{
				"-4680889339: 📅 Графік на завтра, 30.11\n\n🏠 Малиняки (1.1)\n🟢 Світло буде весь день\n\n🏠 Муроване (2.1)\n🔴 Без світла:\n• 18:00–21:00",
				"-4918514634: 📅 Графік на завтра, 30.11\n\n🏠 Малиняки (1.1)\n🟢 Світло буде весь день\n\n🏠 Муроване (2.1)\n🔴 Без світла:\n• 18:00–21:00",
			},
		},
		{
			name:  "only the changed group is announced",
			pages: []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 12:00 до 16:00.</p>`},
			want: []string{
				"-4680889339: 🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Муроване (2.1)\n🔴 Без світла:\n• 12:00–16:00",
				"-4918514634: 🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Муроване (2.1)\n🔴 Без світла:\n• 12:00–16:00",
			},
		},
		{
			name:    "format change alerts every chat once",
			pages:   []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Щось нове.</p>`},
			wantErr: true,
			want: []string{
				"-4680889339: " + msgFormatError,
				"-4918514634: " + msgFormatError,
			},
		},
		{
			name:    "format change stays quiet",
			pages:   []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Щось нове.</p>`},
			wantErr: true,
		},
		{
			name:     "transient error is silent",
			fetchErr: errors.New("503 Service Unavailable"),
			wantErr:  true,
		},
		{
			name:  "recovery is silent",
			pages: []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 12:00 до 16:00.</p>`},
		},
		{
			name: "nothing published is silent",
		},
		{
			name:     "send failure in one chat does not block the other",
			pages:    []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 08:00 до 10:00, з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 12:00 до 16:00.</p>`},
			failChat: "-4918514634",
			wantErr:  true,
			want: []string{
				"-4680889339: 🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Малиняки (1.1)\n🔴 Без світла:\n• 08:00–10:00\n• 18:00–21:00",
			},
		},
		{
			name:  "failed message is retried only where it failed",
			pages: []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 08:00 до 10:00, з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 12:00 до 16:00.</p>`},
			want: []string{
				"-4918514634: 🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Малиняки (1.1)\n🔴 Без світла:\n• 08:00–10:00\n• 18:00–21:00",
			},
		},
		{
			name:    "two pages for one day are a format change",
			pages:   []string{`<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 08:00 до 10:00, з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 12:00 до 16:00.</p>`, `<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p><p>Група 2.1. Електроенергії немає з 12:00 до 16:00.</p>`},
			wantErr: true,
			want: []string{
				"-4680889339: " + msgFormatError,
				"-4918514634: " + msgFormatError,
			},
		},
		{
			name:  "next day (23:30 UTC is the 30th in Kyiv): already announced",
			pages: []string{`<p>Графік погодинних відключень на 30.11.2026</p><p>Група 1.1. Електроенергія є.</p><p>Група 2.1. Електроенергії немає з 18:00 до 21:00.</p>`},
			now:   time.Date(2026, 11, 29, 23, 30, 0, 0, time.UTC),
		},
	} {
		days, fetchErr := parsePages(body(t, tt.pages...))
		if tt.fetchErr != nil {
			days, fetchErr = nil, tt.fetchErr
		}
		var sent []string
		send := func(_ context.Context, chat, text string) error {
			if chat == tt.failChat {
				return errors.New("telegram down")
			}
			sent = append(sent, chat+": "+text)
			return nil
		}
		err := run(t.Context(), st, days, fetchErr, send, cmp.Or(tt.now, time.Date(2026, 11, 29, 10, 0, 0, 0, kyiv)))
		require.Equal(t, tt.wantErr, err != nil, "%s: run() error = %v", tt.name, err)
		require.Equal(t, tt.want, sent, tt.name)
	}
	assert.NotContains(t, st.Days, "2026-11-29", "yesterday not pruned")
}

func TestState_saveLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	st, err := loadState(filepath.Join(dir, "missing.json"))
	require.NoError(t, err)
	assert.Equal(t, &state{}, st)

	path := filepath.Join(dir, "state.json")
	want := &state{Days: map[string]announced{
		"2026-11-29": {
			"-4680889339": {"1.1": {{From: "18:00", To: "21:00"}}, "2.1": {}},
			"-4918514634": {"1.1": {{From: "18:00", To: "21:00"}}},
		},
		"2026-11-30": {"-4680889339": {"1.1": {}, "2.1": {}}},
	}, FormatError: true}
	require.NoError(t, want.save(path))
	got, err := loadState(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	first, err := os.ReadFile(path)
	require.NoError(t, err)
	for range 20 {
		require.NoError(t, want.save(path))
		again, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, string(first), string(again), "same state must give the same bytes")
	}

	require.NoError(t, os.WriteFile(path, []byte("{nope"), 0o644))
	_, err = loadState(path)
	assert.Error(t, err)
}
