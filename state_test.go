package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func day(d int) time.Time { return time.Date(2026, time.November, d, 0, 0, 0, 0, kyiv) }

func TestLoadState(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	t.Run("missing file gives empty state", func(t *testing.T) {
		t.Parallel()
		st, err := LoadState(filepath.Join(dir, "missing.json"))
		if err != nil {
			t.Fatalf("LoadState() error = %v", err)
		}
		if st.Schedules == nil || len(st.Schedules) != 0 || st.FormatError {
			t.Errorf("LoadState() = %+v, want empty state", st)
		}
	})

	t.Run("corrupt file is an error", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(dir, "corrupt.json")
		if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadState(path); err == nil {
			t.Error("LoadState() error = nil, want parse error")
		}
	})
}

func TestState_Save(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state.json")
	want := &State{Schedules: map[string]string{"2026-11-29": "18:00-21:00"}, FormatError: true}

	if err := want.Save(path); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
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
	evening := Schedule{Date: day(29), Outages: []Outage{{"18:00", "21:00"}}}
	morning := Schedule{Date: day(29), Outages: []Outage{{"08:00", "11:30"}}}
	tomorrow := Schedule{Date: day(30)}
	yesterday := Schedule{Date: day(28), Outages: []Outage{{"10:00", "12:00"}}}

	tests := []struct {
		name      string
		announced map[string]string
		schedules []Schedule
		want      []Change
	}{
		{
			name:      "new date",
			announced: map[string]string{},
			schedules: []Schedule{evening},
			want:      []Change{{Schedule: evening}},
		},
		{
			name:      "already announced",
			announced: map[string]string{"2026-11-29": "18:00-21:00"},
			schedules: []Schedule{evening},
			want:      nil,
		},
		{
			name:      "schedule changed",
			announced: map[string]string{"2026-11-29": "18:00-21:00"},
			schedules: []Schedule{morning},
			want:      []Change{{Schedule: morning, Updated: true}},
		},
		{
			name:      "tomorrow published",
			announced: map[string]string{"2026-11-29": "18:00-21:00"},
			schedules: []Schedule{evening, tomorrow},
			want:      []Change{{Schedule: tomorrow}},
		},
		{
			name:      "past dates ignored",
			announced: map[string]string{},
			schedules: []Schedule{yesterday},
			want:      nil,
		},
		{
			name:      "duplicate date reported once",
			announced: map[string]string{},
			schedules: []Schedule{evening, evening},
			want:      []Change{{Schedule: evening}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := &State{Schedules: tt.announced}
			if got := st.Changed(tt.schedules, day(29)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Changed() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestState_Record(t *testing.T) {
	t.Parallel()
	st := &State{Schedules: map[string]string{}}
	st.Record(Schedule{Date: day(30), Outages: []Outage{{"08:00", "10:00"}}})
	if got := st.Schedules["2026-11-30"]; got != "08:00-10:00" {
		t.Errorf("Schedules[2026-11-30] = %q, want %q", got, "08:00-10:00")
	}
}

func TestState_Prune(t *testing.T) {
	t.Parallel()
	st := &State{Schedules: map[string]string{
		"2026-11-28": "power",
		"2026-11-29": "18:00-21:00",
		"2026-11-30": "power",
	}}
	st.Prune(day(29))
	want := map[string]string{"2026-11-29": "18:00-21:00", "2026-11-30": "power"}
	if !reflect.DeepEqual(st.Schedules, want) {
		t.Errorf("after Prune = %v, want %v", st.Schedules, want)
	}
}
