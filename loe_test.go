package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// realPage is the "Today" page as returned by the API on 28.11.2026 (trimmed).
const realPage = `<div><p><b>Графік погодинних відключень на 29.11.2026</b></p>
<p><b>Інформація станом на 21:43 28.11.2026</b></p>
<p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p>
<p>Група 1.2. Електроенергії немає з 15:00 до 18:30.</p>
<p>Група 3.1. Електроенергія є.</p>
</div>`

func TestSchedule_Summary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		outages []Outage
		want    string
	}{
		{name: "power all day", outages: nil, want: "power"},
		{name: "one outage", outages: []Outage{{"18:00", "21:00"}}, want: "18:00-21:00"},
		{
			name:    "two outages",
			outages: []Outage{{"08:00", "10:00"}, {"22:00", "24:00"}},
			want:    "08:00-10:00,22:00-24:00",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (Schedule{Outages: tt.outages}).Summary(); got != tt.want {
				t.Errorf("Summary() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFetchSchedules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  int
		body    string
		want    []string
		wantErr bool
	}{
		{
			name:   "skips empty pages",
			status: http.StatusOK,
			body: `{"hydra:member":[{"menuItems":[
				{"name":"Today","rawHtml":"<p>today</p>"},
				{"name":"Arhiv","rawHtml":""},
				{"name":"Tomorrow","rawHtml":"  "}]}]}`,
			want: []string{"<p>today</p>"},
		},
		{
			name:   "plain array format",
			status: http.StatusOK,
			body: `[{"id":9,"menuItems":[
				{"name":"Today","rawHtml":"<p>today</p>"},
				{"name":"Arhiv"},
				{"name":"Tomorrow","rawHtml":""}]}]`,
			want: []string{"<p>today</p>"},
		},
		{
			name:   "today and tomorrow",
			status: http.StatusOK,
			body: `{"hydra:member":[{"menuItems":[
				{"name":"Today","rawHtml":"a"},
				{"name":"Tomorrow","rawHtml":"b"}]}]}`,
			want: []string{"a", "b"},
		},
		{name: "server error", status: http.StatusInternalServerError, body: "oops", wantErr: true},
		{name: "invalid json", status: http.StatusOK, body: "<html>", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)

			got, err := FetchSchedules(t.Context(), srv.Client(), srv.URL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FetchSchedules() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("FetchSchedules() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseSchedule(t *testing.T) {
	t.Parallel()
	nov29 := time.Date(2026, time.November, 29, 0, 0, 0, 0, kyiv)
	tests := []struct {
		name    string
		page    string
		group   string
		want    Schedule
		wantErr error
	}{
		{
			name:  "real page, one outage",
			page:  realPage,
			group: "1.1",
			want:  Schedule{Group: "1.1", Date: nov29, Outages: []Outage{{"18:00", "21:00"}}},
		},
		{
			name:  "real page, power all day",
			page:  realPage,
			group: "3.1",
			want:  Schedule{Group: "3.1", Date: nov29},
		},
		{
			name: "several outages in one line",
			page: `<p>Графік погодинних відключень на 29.11.2026</p>
<p>Група 1.1. Електроенергії немає з 00:00 до 02:00, з 08:00 до 11:30, з 22:00 до 24:00.</p>`,
			group: "1.1",
			want: Schedule{Group: "1.1", Date: nov29, Outages: []Outage{
				{"00:00", "02:00"}, {"08:00", "11:30"}, {"22:00", "24:00"},
			}},
		},
		{
			name: "html entities and extra spaces",
			page: `<p>Графік погодинних відключень на 29.11.2026</p>
<p>  Група 1.1. Електроенергії&nbsp;немає з 18:00 до 21:00.  </p>`,
			group: "1.1",
			want:  Schedule{Group: "1.1", Date: nov29, Outages: []Outage{{"18:00", "21:00"}}},
		},
		{
			name:    "group 1.1 does not match 1.10",
			page:    `<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.10. Електроенергія є.</p>`,
			group:   "1.1",
			wantErr: ErrGroupNotFound,
		},
		{
			name:    "group missing",
			page:    realPage,
			group:   "6.2",
			wantErr: ErrGroupNotFound,
		},
		{
			name:    "date missing",
			page:    `<p>Група 1.1. Електроенергія є.</p>`,
			group:   "1.1",
			wantErr: ErrDateNotFound,
		},
		{
			name:    "unknown line format",
			page:    `<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Уточнюється.</p>`,
			group:   "1.1",
			wantErr: ErrUnrecognizedLine,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSchedule(tt.page, tt.group)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseSchedule() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.Group != tt.want.Group {
				t.Errorf("Group = %q, want %q", got.Group, tt.want.Group)
			}
			if !got.Date.Equal(tt.want.Date) {
				t.Errorf("Date = %v, want %v", got.Date, tt.want.Date)
			}
			if !slices.Equal(got.Outages, tt.want.Outages) {
				t.Errorf("Outages = %v, want %v", got.Outages, tt.want.Outages)
			}
		})
	}
}
