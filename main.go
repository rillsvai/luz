// Command luz posts Lvivoblenergo power outage schedules to Telegram chats
// whenever they are published or change. It needs TELEGRAM_TOKEN; -dry-run
// prints the messages instead and saves nothing.
package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

var names = map[string]string{
	"1.1": "Малиняки",
	"2.1": "Муроване",
}

var chats = map[string][]string{
	"-4680889339": {"1.1", "2.1"},
	"-4918514634": {"1.1", "2.1"}, // home
}

const (
	statePath   = "state.json"
	telegramURL = "https://api.telegram.org"
)

const msgFormatError = "⚠️ Не вдається прочитати графік Львівобленерго — схоже, змінився формат сайту.\n" +
	"Поки бот не полагоджено, перевіряйте вручну: https://poweron.loe.lviv.ua"

type sendFunc = func(ctx context.Context, chat, text string) error

func main() {
	log.SetFlags(0)
	log.SetPrefix("luz: ")
	dryRun := flag.Bool("dry-run", false, "print messages instead of sending them; do not save state")
	flag.Parse()

	send := func(_ context.Context, chat, text string) error {
		fmt.Printf("→ %s\n%s\n\n", chat, text)
		return nil
	}
	if !*dryRun {
		token := os.Getenv("TELEGRAM_TOKEN")
		if token == "" {
			log.Fatal("TELEGRAM_TOKEN must be set")
		}
		send = func(ctx context.Context, chat, text string) error {
			return sendTelegram(ctx, telegramURL, token, chat, text)
		}
	}

	st, err := loadState(statePath)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	days, err := fetch(ctx, loeURL)
	err = run(ctx, st, days, err, send, time.Now())
	cancel()
	// Saved even after an error: st remembers that the format alert was sent.
	if !*dryRun {
		err = errors.Join(err, st.save(statePath))
	}
	if err != nil {
		log.Fatal(err)
	}
}

// run tells each chat what changed for its groups in the fetched days since
// the last run, recording it in st.
func run(ctx context.Context, st *state, days [][]schedule, fetchErr error, send sendFunc, now time.Time) error {
	y, m, d := now.In(kyiv).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, kyiv)
	chatIDs := slices.Sorted(maps.Keys(chats))

	if err := fetchErr; err != nil {
		// Only a format change is announced, once; transient failures
		// (network, 5xx) are retried silently next run.
		if errors.Is(err, errFormat) && !st.FormatError {
			st.FormatError = true
			for _, chat := range chatIDs {
				err = errors.Join(err, send(ctx, chat, msgFormatError))
			}
		}
		return err
	}
	st.FormatError = false

	if st.Days == nil {
		st.Days = map[string]announced{}
	}
	var errs []error
	for _, chat := range chatIDs {
		for _, day := range days {
			if day[0].Date.Before(today) {
				continue
			}
			// news are chat's groups whose outages differ from what chat was
			// last told; updated if all of them had been told before.
			date := day[0].Date.Format(time.DateOnly)
			var news []schedule
			updated := true
			for _, s := range day {
				prev, ok := st.Days[date][chat][s.Group]
				if !slices.Contains(chats[chat], s.Group) || ok && slices.Equal(prev, s.Outages) {
					continue
				}
				news = append(news, s)
				updated = updated && ok
			}
			if len(news) == 0 {
				continue
			}
			if err := send(ctx, chat, formatSchedules(news, updated, today)); err != nil {
				errs = append(errs, err) // not recorded, so it is retried next run
				break
			}
			if st.Days[date] == nil {
				st.Days[date] = announced{}
			}
			if st.Days[date][chat] == nil {
				st.Days[date][chat] = map[string][]outage{}
			}
			for _, s := range news {
				st.Days[date][chat][s.Group] = s.Outages
			}
		}
	}
	// ISO dates sort as strings.
	maps.DeleteFunc(st.Days, func(date string, _ announced) bool { return date < today.Format(time.DateOnly) })
	return errors.Join(errs...)
}

// formatSchedules renders one message for schedules that share a date, e.g.
//
//	📅 Графік на завтра, 30.11
//
//	🏠 Малиняки (1.1)
//	🔴 Без світла:
//	• 18:00–21:00
//
//	🏠 Муроване (2.1)
//	🟢 Світло буде весь день
func formatSchedules(ss []schedule, updated bool, today time.Time) string {
	icon, title := "📅", "Графік"
	if updated {
		icon, title = "🔄", "Оновлений графік"
	}
	date := ss[0].Date
	label := date.Format("02.01")
	switch {
	case date.Equal(today):
		label = "сьогодні, " + label
	case date.Equal(today.AddDate(0, 0, 1)):
		label = "завтра, " + label
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s на %s", icon, title, label)
	for _, s := range ss {
		fmt.Fprintf(&b, "\n\n🏠 %s (%s)\n", names[s.Group], s.Group)
		if len(s.Outages) == 0 {
			b.WriteString("🟢 Світло буде весь день")
			continue
		}
		b.WriteString("🔴 Без світла:")
		for _, o := range s.Outages {
			fmt.Fprintf(&b, "\n• %s–%s", o.From, o.To)
		}
	}
	return b.String()
}

func sendTelegram(ctx context.Context, apiURL, token, chat, text string) error {
	form := url.Values{"chat_id": {chat}, "text": {text}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		apiURL+"/bot"+token+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("telegram: build request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			err = urlErr.Err
		}
		return fmt.Errorf("telegram: send message: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, 1<<20), &result); err != nil {
		return fmt.Errorf("telegram: unexpected response (status %s)", resp.Status)
	}
	if !result.OK {
		return fmt.Errorf("telegram: %s (status %s)", result.Description, resp.Status)
	}
	return nil
}
