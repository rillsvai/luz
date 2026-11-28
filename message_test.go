package main

import (
	"testing"
	"time"
)

func TestFormatChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change Change
		want   string
	}{
		{
			name:   "tomorrow, one outage",
			change: Change{Schedule: Schedule{Date: day(30), Outages: []Outage{{"18:00", "21:00"}}}},
			want:   "📅 Графік на завтра, 30.11 — група 1.1\n🔴 Без світла:\n• 18:00–21:00",
		},
		{
			name: "today updated, two outages",
			change: Change{Updated: true, Schedule: Schedule{Date: day(29), Outages: []Outage{
				{"08:00", "11:30"}, {"18:00", "21:00"},
			}}},
			want: "🔄 Оновлений графік на сьогодні, 29.11 — група 1.1\n🔴 Без світла:\n• 08:00–11:30\n• 18:00–21:00",
		},
		{
			name:   "power all day",
			change: Change{Schedule: Schedule{Date: day(30)}},
			want:   "📅 Графік на завтра, 30.11 — група 1.1\n🟢 Світло буде весь день",
		},
		{
			name:   "later date has no label",
			change: Change{Schedule: Schedule{Date: time.Date(2026, time.December, 1, 0, 0, 0, 0, kyiv)}},
			want:   "📅 Графік на 01.12 — група 1.1\n🟢 Світло буде весь день",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := FormatChange(tt.change, "1.1", day(29)); got != tt.want {
				t.Errorf("FormatChange() =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestStartOfDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{name: "afternoon in Kyiv", in: time.Date(2026, 11, 29, 15, 4, 5, 0, kyiv), want: day(29)},
		// 23:30 UTC on the 28th is already 01:30 on the 29th in Kyiv (UTC+2).
		{name: "UTC late evening is next day in Kyiv", in: time.Date(2026, 11, 28, 23, 30, 0, 0, time.UTC), want: day(29)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := startOfDay(tt.in); !got.Equal(tt.want) {
				t.Errorf("startOfDay(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
