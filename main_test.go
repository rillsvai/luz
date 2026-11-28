package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSender records messages and can be told to fail.
type fakeSender struct {
	sent []string
	fail bool
}

func (f *fakeSender) Send(_ context.Context, text string) error {
	if f.fail {
		return errors.New("telegram down")
	}
	f.sent = append(f.sent, text)
	return nil
}

func page(date, line string) string {
	return "<p>Графік погодинних відключень на " + date + "</p><p>" + line + "</p>"
}

// fakeAPI serves whatever body is currently stored in it.
func fakeAPI(t *testing.T) (*httptest.Server, func(pages ...string)) {
	t.Helper()
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body.Load().([]byte))
	}))
	t.Cleanup(srv.Close)

	set := func(pages ...string) {
		items := make([]map[string]string, len(pages))
		for i, p := range pages {
			items[i] = map[string]string{"rawHtml": p}
		}
		data, err := json.Marshal([]map[string]any{{"menuItems": items}})
		if err != nil {
			t.Fatal(err)
		}
		body.Store(data)
	}
	return srv, set
}

// TestRun simulates consecutive cron runs against a changing API.
func TestRun(t *testing.T) {
	t.Parallel()
	srv, setPages := fakeAPI(t)
	statePath := filepath.Join(t.TempDir(), "state.json")
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, kyiv)
	out := &fakeSender{}

	step := func(name string, wantErr bool, want ...string) {
		t.Helper()
		out.sent = nil
		err := run(t.Context(), srv.Client(), srv.URL, out, statePath, now, true)
		if (err != nil) != wantErr {
			t.Fatalf("%s: run() error = %v, wantErr %v", name, err, wantErr)
		}
		if !slices.Equal(out.sent, want) {
			t.Fatalf("%s: sent %q, want %q", name, out.sent, want)
		}
	}

	today := page("29.11.2026", "Група 1.1. Електроенергії немає з 18:00 до 21:00.")
	setPages(today)
	step("first run announces today", false,
		"📅 Графік на сьогодні, 29.11 — група 1.1\n🔴 Без світла:\n• 18:00–21:00")
	step("nothing changed", false)

	setPages(today, page("30.11.2026", "Група 1.1. Електроенергія є."))
	step("tomorrow published", false,
		"📅 Графік на завтра, 30.11 — група 1.1\n🟢 Світло буде весь день")

	changed := page("29.11.2026", "Група 1.1. Електроенергії немає з 19:00 до 22:00.")
	setPages(changed)
	step("today changed", false,
		"🔄 Оновлений графік на сьогодні, 29.11 — група 1.1\n🔴 Без світла:\n• 19:00–22:00")

	setPages(page("29.11.2026", "Група 1.1. Щось нове."))
	step("format change alerts once", true, msgFormatError)
	step("format change stays quiet", true)

	setPages(changed)
	step("recovery is announced", false, msgFormatFixed)

	setPages(page("29.11.2026", "Група 1.1. Електроенергії немає з 08:00 до 10:00."))
	out.fail = true
	step("send failure", true)
	out.fail = false
	step("failed message is retried", false,
		"🔄 Оновлений графік на сьогодні, 29.11 — група 1.1\n🔴 Без світла:\n• 08:00–10:00")
}

func TestRun_transientErrorIsSilent(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "maintenance", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	out := &fakeSender{}

	err := run(t.Context(), srv.Client(), srv.URL, out, filepath.Join(t.TempDir(), "state.json"), time.Now(), true)
	if err == nil {
		t.Fatal("run() error = nil, want error")
	}
	if len(out.sent) != 0 {
		t.Errorf("sent %q, want nothing for a transient error", out.sent)
	}
}

func TestRun_dryRunDoesNotSave(t *testing.T) {
	t.Parallel()
	srv, setPages := fakeAPI(t)
	setPages(page("29.11.2026", "Група 1.1. Електроенергія є."))
	statePath := filepath.Join(t.TempDir(), "state.json")

	if err := run(t.Context(), srv.Client(), srv.URL, &fakeSender{}, statePath, time.Now(), false); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if st, err := LoadState(statePath); err != nil || len(st.Schedules) != 0 {
		t.Errorf("state = %+v, %v; want nothing saved", st, err)
	}
}
