package bot

import (
	"reflect"
	"testing"
	"time"

	"github.com/rillsvai/luz/internal/loe"
)

func day(d int) time.Time { return time.Date(2026, time.November, d, 0, 0, 0, 0, loe.Location) }

var testNames = map[string]string{"1.1": "Малиняки", "2.1": "Муроване"}

func TestFormatChanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		changes []change
		want    string
	}{
		{
			name: "tomorrow, one group",
			changes: []change{
				{Schedule: loe.Schedule{Group: "1.1", Date: day(30), Outages: []loe.Outage{{From: "18:00", To: "21:00"}}}},
			},
			want: "📅 Графік на завтра, 30.11\n\n🏠 Малиняки\n🔴 Без світла:\n• 18:00–21:00",
		},
		{
			name: "both groups in one message",
			changes: []change{
				{Schedule: loe.Schedule{Group: "1.1", Date: day(30), Outages: []loe.Outage{{From: "08:00", To: "11:30"}, {From: "18:00", To: "21:00"}}}},
				{Schedule: loe.Schedule{Group: "2.1", Date: day(30)}},
			},
			want: "📅 Графік на завтра, 30.11\n\n" +
				"🏠 Малиняки\n🔴 Без світла:\n• 08:00–11:30\n• 18:00–21:00\n\n" +
				"🏠 Муроване\n🟢 Світло буде весь день",
		},
		{
			name: "all updated",
			changes: []change{
				{Updated: true, Schedule: loe.Schedule{Group: "2.1", Date: day(29), Outages: []loe.Outage{{From: "11:30", To: "15:00"}}}},
			},
			want: "🔄 Оновлений графік на сьогодні, 29.11\n\n🏠 Муроване\n🔴 Без світла:\n• 11:30–15:00",
		},
		{
			name: "mixed new and updated uses the new header",
			changes: []change{
				{Updated: true, Schedule: loe.Schedule{Group: "1.1", Date: day(29)}},
				{Schedule: loe.Schedule{Group: "2.1", Date: day(29)}},
			},
			want: "📅 Графік на сьогодні, 29.11\n\n🏠 Малиняки\n🟢 Світло буде весь день\n\n🏠 Муроване\n🟢 Світло буде весь день",
		},
		{
			name: "unknown group falls back to its id, later date has no label",
			changes: []change{
				{Schedule: loe.Schedule{Group: "6.2", Date: time.Date(2026, time.December, 1, 0, 0, 0, 0, loe.Location)}},
			},
			want: "📅 Графік на 01.12\n\n🏠 група 6.2\n🟢 Світло буде весь день",
		},
		{name: "no changes", changes: nil, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := formatChanges(tt.changes, testNames, day(29)); got != tt.want {
				t.Errorf("formatChanges() =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestGroupByDate(t *testing.T) {
	t.Parallel()
	a29 := change{Schedule: loe.Schedule{Group: "1.1", Date: day(29)}}
	b29 := change{Schedule: loe.Schedule{Group: "2.1", Date: day(29)}}
	a30 := change{Schedule: loe.Schedule{Group: "1.1", Date: day(30)}}
	b30 := change{Schedule: loe.Schedule{Group: "2.1", Date: day(30)}}

	got := groupByDate([]change{a29, b29, a30, b30})
	want := [][]change{{a29, b29}, {a30, b30}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groupByDate() = %+v, want %+v", got, want)
	}
	if got := groupByDate(nil); got != nil {
		t.Errorf("groupByDate(nil) = %+v, want nil", got)
	}
}

func TestStartOfDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{name: "afternoon in Kyiv", in: time.Date(2026, 11, 29, 15, 4, 5, 0, loe.Location), want: day(29)},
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
