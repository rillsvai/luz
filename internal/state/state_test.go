package state

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rillsvai/luz/internal/loe"
)

func day(d int) time.Time { return time.Date(2026, time.November, d, 0, 0, 0, 0, loe.Location) }

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	t.Run("missing file gives empty state", func(t *testing.T) {
		t.Parallel()
		st, err := Load(filepath.Join(dir, "missing.json"))
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if st.Groups == nil || len(st.Groups) != 0 || st.FormatError {
			t.Errorf("Load() = %+v, want empty state", st)
		}
	})

	t.Run("corrupt file is an error", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(dir, "corrupt.json")
		if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Error("Load() error = nil, want parse error")
		}
	})
}

func TestState_Save(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	want := &State{
		Groups:      map[string]map[string]string{"1.1": {"2026-11-29": "18:00-21:00"}},
		FormatError: true,
	}

	if err := want.Save(path); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temporary file left behind: %v", err)
	}
}

func TestState_Changed(t *testing.T) {
	t.Parallel()
	evening := loe.Schedule{Group: "1.1", Date: day(29), Outages: []loe.Outage{{From: "18:00", To: "21:00"}}}
	morning := loe.Schedule{Group: "1.1", Date: day(29), Outages: []loe.Outage{{From: "08:00", To: "11:30"}}}
	otherGroup := loe.Schedule{Group: "2.1", Date: day(29), Outages: []loe.Outage{{From: "18:00", To: "21:00"}}}
	tomorrow := loe.Schedule{Group: "1.1", Date: day(30)}
	yesterday := loe.Schedule{Group: "1.1", Date: day(28), Outages: []loe.Outage{{From: "10:00", To: "12:00"}}}
	announced := map[string]map[string]string{"1.1": {"2026-11-29": "18:00-21:00"}}

	tests := []struct {
		name      string
		announced map[string]map[string]string
		schedules []loe.Schedule
		want      []Change
	}{
		{
			name:      "new date",
			announced: map[string]map[string]string{},
			schedules: []loe.Schedule{evening},
			want:      []Change{{Schedule: evening}},
		},
		{
			name:      "already announced",
			announced: announced,
			schedules: []loe.Schedule{evening},
			want:      nil,
		},
		{
			name:      "schedule changed",
			announced: announced,
			schedules: []loe.Schedule{morning},
			want:      []Change{{Schedule: morning, Updated: true}},
		},
		{
			name:      "same schedule in another group is new",
			announced: announced,
			schedules: []loe.Schedule{evening, otherGroup},
			want:      []Change{{Schedule: otherGroup}},
		},
		{
			name:      "tomorrow published",
			announced: announced,
			schedules: []loe.Schedule{evening, tomorrow},
			want:      []Change{{Schedule: tomorrow}},
		},
		{
			name:      "past dates ignored",
			announced: map[string]map[string]string{},
			schedules: []loe.Schedule{yesterday},
			want:      nil,
		},
		{
			name:      "duplicate group and date reported once",
			announced: map[string]map[string]string{},
			schedules: []loe.Schedule{evening, evening},
			want:      []Change{{Schedule: evening}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := &State{Groups: tt.announced}
			if got := st.Changed(tt.schedules, day(29)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Changed() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestState_Record(t *testing.T) {
	t.Parallel()
	st := &State{Groups: map[string]map[string]string{}}
	st.Record(loe.Schedule{Group: "2.1", Date: day(30), Outages: []loe.Outage{{From: "08:00", To: "10:00"}}})
	if got := st.Groups["2.1"]["2026-11-30"]; got != "08:00-10:00" {
		t.Errorf("Groups[2.1][2026-11-30] = %q, want %q", got, "08:00-10:00")
	}
}

func TestState_Prune(t *testing.T) {
	t.Parallel()
	st := &State{Groups: map[string]map[string]string{
		"1.1": {"2026-11-28": "power", "2026-11-29": "18:00-21:00"},
		"2.1": {"2026-11-28": "power"},
	}}
	st.Prune(day(29))
	want := map[string]map[string]string{"1.1": {"2026-11-29": "18:00-21:00"}}
	if !reflect.DeepEqual(st.Groups, want) {
		t.Errorf("after Prune = %v, want %v", st.Groups, want)
	}
}
