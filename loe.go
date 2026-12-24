package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // GitHub runners may lack zoneinfo; embed it.
)

// loeURL is Lvivoblenergo's public but undocumented schedule endpoint.
const loeURL = "https://api.loe.lviv.ua/api/menus?page=1&type=photo-grafic"

var kyiv, _ = time.LoadLocation("Europe/Kyiv") // cannot fail: tzdata is embedded

var (
	tagRe      = regexp.MustCompile(`<[^>]+>`)
	dateRe     = regexp.MustCompile(`відключень на (\d{2}\.\d{2}\.\d{4})`)
	groupRe    = regexp.MustCompile(`(?m)^\s*Група (\d+\.\d+)\.(.*)$`)
	intervalRe = regexp.MustCompile(`з (\d{2}:\d{2}) до (\d{2}:\d{2})`)
)

// errFormat means the API answered, but not in a shape we understand: the
// API probably changed and the parser needs updating. Other errors (network,
// 5xx) are transient.
var errFormat = errors.New("unexpected schedule format")

// outage times are "HH:MM", Kyiv local time.
type outage struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// An empty Outages slice means power all day.
type schedule struct {
	Group   string    // e.g. "1.1"
	Date    time.Time // midnight in Kyiv
	Outages []outage
}

func fetch(ctx context.Context, url string) ([][]schedule, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch schedules: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: endpoint gone (status %s)", errFormat, resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch schedules: unexpected status %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read schedules: %w", err)
	}
	return parsePages(body)
}

// parsePages parses the published pages (today, tomorrow…), one date each,
// skipping empty ones: one slice per page, with the groups of names in order.
// No days means LOE has nothing published.
func parsePages(body []byte) ([][]schedule, error) {
	type menu struct {
		MenuItems []struct {
			RawHTML *string `json:"rawHtml"` // nil if absent or null, as in the archive
		} `json:"menuItems"`
	}
	// LOE switches between a plain array of menus and {"hydra:member": [...]}.
	var menus []menu
	if err := json.Unmarshal(body, &menus); err != nil {
		var res struct {
			Members []menu `json:"hydra:member"`
		}
		if err := json.Unmarshal(body, &res); err != nil {
			return nil, fmt.Errorf("%w: decode: %w", errFormat, err)
		}
		menus = res.Members
	}

	var days [][]schedule
	known := false
	for _, m := range menus {
		for _, item := range m.MenuItems {
			if item.RawHTML == nil {
				continue
			}
			known = true
			if strings.TrimSpace(*item.RawHTML) == "" {
				continue
			}
			day, err := parse(*item.RawHTML, slices.Sorted(maps.Keys(names)))
			if err != nil {
				return nil, err
			}
			// Two versions of one day would be announced alternately every run.
			if slices.ContainsFunc(days, func(d []schedule) bool { return d[0].Date.Equal(day[0].Date) }) {
				return nil, fmt.Errorf("%w: two pages for %s", errFormat, day[0].Date.Format("02.01.2006"))
			}
			days = append(days, day)
		}
	}
	if !known {
		// LOE blanks unused pages but keeps their rawHtml: none at all means
		// the JSON shape changed.
		return nil, fmt.Errorf("%w: no pages", errFormat)
	}
	return days, nil
}

// parse reads one page: the schedules of groups, in that order.
func parse(rawHTML string, groups []string) ([]schedule, error) {
	text := html.UnescapeString(tagRe.ReplaceAllString(rawHTML, "\n"))

	m := dateRe.FindStringSubmatch(text)
	if m == nil {
		return nil, fmt.Errorf("%w: date not found", errFormat)
	}
	date, err := time.ParseInLocation("02.01.2006", m[1], kyiv)
	if err != nil {
		return nil, fmt.Errorf("%w: date %q: %w", errFormat, m[1], err)
	}

	lines := map[string]string{} // group → rest of its line
	for _, l := range groupRe.FindAllStringSubmatch(text, -1) {
		lines[l[1]] = l[2]
	}

	day := make([]schedule, 0, len(groups))
	for _, g := range groups {
		line, ok := lines[g]
		if !ok {
			return nil, fmt.Errorf("%w: group %s not found", errFormat, g)
		}
		s := schedule{Group: g, Date: date}
		for _, iv := range intervalRe.FindAllStringSubmatch(line, -1) {
			s.Outages = append(s.Outages, outage{From: iv[1], To: iv[2]})
		}
		if len(s.Outages) == 0 && !strings.Contains(line, "Електроенергія є") {
			return nil, fmt.Errorf("%w: group %s: %q", errFormat, g, line)
		}
		day = append(day, s)
	}
	return day, nil
}
