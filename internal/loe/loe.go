// Package loe reads the power outage schedules published by Lvivoblenergo (LOE).
package loe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // GitHub runners may lack zoneinfo; embed it.
)

// URL is Lvivoblenergo's public (undocumented) schedule endpoint.
const URL = "https://api.loe.lviv.ua/api/menus?page=1&type=photo-grafic"

// Location is the time zone of all schedule dates and times.
var Location = mustLoadLocation("Europe/Kyiv")

var (
	tagRe      = regexp.MustCompile(`<[^>]+>`)
	dateRe     = regexp.MustCompile(`відключень на (\d{2}\.\d{2}\.\d{4})`)
	intervalRe = regexp.MustCompile(`з (\d{2}:\d{2}) до (\d{2}:\d{2})`)
)

// Format errors: the API answered, but not in a shape we understand.
// They usually mean the API changed and the parser needs updating.
var (
	ErrUnexpectedResponse = errors.New("unexpected API response")
	ErrDateNotFound       = errors.New("schedule date not found")
	ErrGroupNotFound      = errors.New("group not found in schedule")
	ErrUnrecognizedLine   = errors.New("unrecognized group line")
)

// IsFormatError reports whether err means the API format changed, as opposed
// to a transient network or server failure.
func IsFormatError(err error) bool {
	return errors.Is(err, ErrUnexpectedResponse) ||
		errors.Is(err, ErrDateNotFound) ||
		errors.Is(err, ErrGroupNotFound) ||
		errors.Is(err, ErrUnrecognizedLine)
}

// Outage is a period without power, as "HH:MM" Kyiv local time.
type Outage struct {
	From, To string
}

// Schedule is one day's outage plan for a single group.
// An empty Outages slice means power all day.
type Schedule struct {
	Group   string    // e.g. "1.1"
	Date    time.Time // midnight, Europe/Kyiv
	Outages []Outage
}

// Summary returns a compact, comparable form of the schedule:
// "power" or "18:00-21:00,22:00-24:00".
func (s Schedule) Summary() string {
	if len(s.Outages) == 0 {
		return "power"
	}
	parts := make([]string, len(s.Outages))
	for i, o := range s.Outages {
		parts[i] = o.From + "-" + o.To
	}
	return strings.Join(parts, ",")
}

// maxBodySize caps the API response we are willing to read (~30 KB in practice).
const maxBodySize = 5 << 20

type menu struct {
	MenuItems []struct {
		RawHTML string `json:"rawHtml"`
	} `json:"menuItems"`
}

// FetchPages downloads the published schedule pages (today, tomorrow…)
// and returns the raw HTML of every non-empty one.
func FetchPages(ctx context.Context, client *http.Client, url string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch schedules: %w", err)
	}
	// Closing a fully read response body has no actionable error.
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch schedules: unexpected status %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("read schedules: %w", err)
	}
	menus, err := decodeMenus(body)
	if err != nil {
		return nil, fmt.Errorf("decode schedules: %w: %w", ErrUnexpectedResponse, err)
	}

	var pages []string
	for _, m := range menus {
		for _, item := range m.MenuItems {
			if strings.TrimSpace(item.RawHTML) != "" {
				pages = append(pages, item.RawHTML)
			}
		}
	}
	return pages, nil
}

// Fetch fetches all published schedules and parses them for
// each group, ordered by page, then by the order of groups.
func Fetch(ctx context.Context, client *http.Client, url string, groups ...string) ([]Schedule, error) {
	pages, err := FetchPages(ctx, client, url)
	if err != nil {
		return nil, err
	}
	schedules := make([]Schedule, 0, len(pages)*len(groups))
	for _, page := range pages {
		for _, group := range groups {
			s, err := Parse(page, group)
			if err != nil {
				return nil, err
			}
			schedules = append(schedules, s)
		}
	}
	return schedules, nil
}

// decodeMenus accepts both shapes the API serves: a plain JSON array of menus,
// or a JSON-LD collection {"hydra:member": [...]}.
func decodeMenus(body []byte) ([]menu, error) {
	body = bytes.TrimSpace(body)
	if len(body) > 0 && body[0] == '[' {
		var menus []menu
		err := json.Unmarshal(body, &menus)
		return menus, err
	}
	var collection struct {
		Members []menu `json:"hydra:member"`
	}
	err := json.Unmarshal(body, &collection)
	return collection.Members, err
}

// Parse extracts the date and the outages of group (e.g. "1.1")
// from one schedule page.
func Parse(rawHTML, group string) (Schedule, error) {
	text := html.UnescapeString(tagRe.ReplaceAllString(rawHTML, "\n"))

	m := dateRe.FindStringSubmatch(text)
	if m == nil {
		return Schedule{}, ErrDateNotFound
	}
	date, err := time.ParseInLocation("02.01.2006", m[1], Location)
	if err != nil {
		return Schedule{}, fmt.Errorf("parse schedule date %q: %w", m[1], err)
	}

	prefix := "Група " + group + "."
	for line := range strings.SplitSeq(text, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), prefix)
		if !ok {
			continue
		}

		s := Schedule{Group: group, Date: date}
		if strings.Contains(rest, "Електроенергія є") {
			return s, nil
		}
		for _, iv := range intervalRe.FindAllStringSubmatch(rest, -1) {
			s.Outages = append(s.Outages, Outage{From: iv[1], To: iv[2]})
		}
		if len(s.Outages) == 0 {
			return Schedule{}, fmt.Errorf("%w %s: %q", ErrUnrecognizedLine, group, strings.TrimSpace(line))
		}
		return s, nil
	}
	return Schedule{}, fmt.Errorf("%w: %s", ErrGroupNotFound, group)
}

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err) // tzdata is embedded, so this cannot happen at runtime.
	}
	return loc
}
