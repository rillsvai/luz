package bot

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rillsvai/luz/internal/loe"
)

// fakeSender records messages as "chat: text" and can be told to fail for
// one chat.
type fakeSender struct {
	sent     []string
	failChat string
}

func (f *fakeSender) Send(_ context.Context, chatID, text string) error {
	if chatID == f.failChat {
		return errors.New("telegram down")
	}
	f.sent = append(f.sent, chatID+": "+text)
	return nil
}

func page(date, line11, line21 string) string {
	return "<p>Графік погодинних відключень на " + date + "</p>" +
		"<p>Група 1.1. " + line11 + "</p><p>Група 2.1. " + line21 + "</p>"
}

const (
	power   = "Електроенергія є."
	evening = "Електроенергії немає з 18:00 до 21:00."
	midday  = "Електроенергії немає з 11:30 до 15:00."
)

// testConfig points Run at a fake API, watching groups 1.1 and 2.1; chat -100
// gets both, chat -200 only 1.1.
func testConfig(srv *httptest.Server, out Sender, statePath string, persist bool) Config {
	return Config{
		Client:    srv.Client(),
		APIURL:    srv.URL,
		Groups:    []Group{{ID: "1.1", Name: "Малиняки"}, {ID: "2.1", Name: "Муроване"}},
		Chats:     []Chat{{ID: "-100", Groups: []string{"1.1", "2.1"}}, {ID: "-200", Groups: []string{"1.1"}}},
		Sender:    out,
		StatePath: statePath,
		Persist:   persist,
	}
}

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
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, loe.Location)
	out := &fakeSender{}

	step := func(name string, wantErr bool, want ...string) {
		t.Helper()
		out.sent = nil
		err := Run(t.Context(), testConfig(srv, out, statePath, true), now)
		if (err != nil) != wantErr {
			t.Fatalf("%s: run() error = %v, wantErr %v", name, err, wantErr)
		}
		if !slices.Equal(out.sent, want) {
			t.Fatalf("%s: sent %q, want %q", name, out.sent, want)
		}
	}

	today := page("29.11.2026", evening, midday)
	setPages(today)
	step("first run announces each chat its groups in one message", false,
		"-100: 📅 Графік на сьогодні, 29.11\n\n"+
			"🏠 Малиняки\n🔴 Без світла:\n• 18:00–21:00\n\n"+
			"🏠 Муроване\n🔴 Без світла:\n• 11:30–15:00",
		"-200: 📅 Графік на сьогодні, 29.11\n\n🏠 Малиняки\n🔴 Без світла:\n• 18:00–21:00")
	step("nothing changed", false)

	setPages(today, page("30.11.2026", power, evening))
	step("tomorrow published", false,
		"-100: 📅 Графік на завтра, 30.11\n\n"+
			"🏠 Малиняки\n🟢 Світло буде весь день\n\n"+
			"🏠 Муроване\n🔴 Без світла:\n• 18:00–21:00",
		"-200: 📅 Графік на завтра, 30.11\n\n🏠 Малиняки\n🟢 Світло буде весь день")

	changed := page("29.11.2026", evening, "Електроенергії немає з 12:00 до 16:00.")
	setPages(changed)
	step("only the changed group is announced, only where it is watched", false,
		"-100: 🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Муроване\n🔴 Без світла:\n• 12:00–16:00")

	setPages(page("29.11.2026", evening, "Щось нове."))
	step("format change alerts every chat once", true, "-100: "+msgFormatError, "-200: "+msgFormatError)
	step("format change stays quiet", true)

	setPages(changed)
	step("recovery is silent", false)

	setPages(page("29.11.2026", evening, "Щось нове."))
	step("a new breakage alerts again", true, "-100: "+msgFormatError, "-200: "+msgFormatError)

	setPages(page("29.11.2026", "Електроенергії немає з 08:00 до 10:00.", "Електроенергії немає з 12:00 до 16:00."))
	update := "🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Малиняки\n🔴 Без світла:\n• 08:00–10:00"
	out.failChat = "-200"
	step("send failure in one chat does not block the other", true, "-100: "+update)
	out.failChat = ""
	step("failed message is retried only where it failed", false, "-200: "+update)
}

func TestRun_transientErrorIsSilent(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "maintenance", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	out := &fakeSender{}

	err := Run(t.Context(), testConfig(srv, out, filepath.Join(t.TempDir(), "state.json"), true), time.Now())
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
	setPages(page("29.11.2026", power, power))
	statePath := filepath.Join(t.TempDir(), "state.json")

	if err := Run(t.Context(), testConfig(srv, &fakeSender{}, statePath, false), time.Now()); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if st, err := loadState(statePath); err != nil || len(st.Chats) != 0 {
		t.Errorf("state = %+v, %v; want nothing saved", st, err)
	}
}
