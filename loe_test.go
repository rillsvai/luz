package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	t.Parallel()
	nov29 := time.Date(2026, time.November, 29, 0, 0, 0, 0, kyiv)
	tests := []struct {
		name    string
		page    string
		groups  []string
		want    []schedule
		wantErr bool
	}{
		{
			name: "real page",
			page: `<div><p><b>Графік погодинних відключень на 29.11.2026</b></p>
<p><b>Інформація станом на 21:43 28.11.2026</b></p>
<p>Група 1.1. Електроенергії немає з 18:00 до 21:00.</p>
<p>Група 1.2. Електроенергії немає з 15:00 до 18:30.</p>
<p>Група 3.1. Електроенергія є.</p>
</div>`,
			groups: []string{"1.1", "3.1"},
			want: []schedule{
				{Group: "1.1", Date: nov29, Outages: []outage{{"18:00", "21:00"}}},
				{Group: "3.1", Date: nov29},
			},
		},
		{
			name: "several outages in one line",
			page: `<p>Графік погодинних відключень на 29.11.2026</p>
<p>Група 1.1. Електроенергії немає з 00:00 до 02:00, з 08:00 до 11:30, з 22:00 до 24:00.</p>`,
			groups: []string{"1.1"},
			want: []schedule{{Group: "1.1", Date: nov29, Outages: []outage{
				{"00:00", "02:00"}, {"08:00", "11:30"}, {"22:00", "24:00"},
			}}},
		},
		{
			name: "html entities and extra spaces",
			page: `<p>Графік погодинних відключень на 29.11.2026</p>
<p>  Група 1.1. Електроенергії&nbsp;немає з 18:00 до 21:00.  </p>`,
			groups: []string{"1.1"},
			want:   []schedule{{Group: "1.1", Date: nov29, Outages: []outage{{"18:00", "21:00"}}}},
		},
		{
			name:    "group 1.1 does not match 1.10",
			page:    `<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.10. Електроенергія є.</p>`,
			groups:  []string{"1.1"},
			wantErr: true,
		},
		{
			name:    "group missing",
			page:    `<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергія є.</p>`,
			groups:  []string{"1.1", "6.2"},
			wantErr: true,
		},
		{
			name:    "date missing",
			page:    `<p>Група 1.1. Електроенергія є.</p>`,
			groups:  []string{"1.1"},
			wantErr: true,
		},
		{
			name:    "impossible date",
			page:    `<p>Графік погодинних відключень на 31.02.2026</p><p>Група 1.1. Електроенергія є.</p>`,
			groups:  []string{"1.1"},
			wantErr: true,
		},
		{
			name:    "unknown line format",
			page:    `<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Уточнюється.</p>`,
			groups:  []string{"1.1"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parse(tt.page, tt.groups)
			if tt.wantErr {
				assert.ErrorIs(t, err, errFormat)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParsePages_bothShapes(t *testing.T) {
	t.Parallel()
	want := [][]schedule{{
		{Group: "1.1", Date: time.Date(2026, time.November, 29, 0, 0, 0, 0, kyiv)},
		{Group: "2.1", Date: time.Date(2026, time.November, 29, 0, 0, 0, 0, kyiv)},
	}}
	for _, body := range []string{
		`[{"id":9,"menuItems":[{"rawHtml":"<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергія є.</p><p>Група 2.1. Електроенергія є.</p>"},{"rawHtml":""}]}]`,
		`{"hydra:member":[{"menuItems":[{"rawHtml":"<p>Графік погодинних відключень на 29.11.2026</p><p>Група 1.1. Електроенергія є.</p><p>Група 2.1. Електроенергія є.</p>"},{"rawHtml":""}]}]}`,
	} {
		got, err := parsePages([]byte(body))
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
}

func TestParsePages_nothingPublished(t *testing.T) {
	t.Parallel()
	days, err := parsePages([]byte(`{"hydra:member":[{"menuItems":[{"name":"Today","rawHtml":""},{"name":"Arhiv","rawHtml":null},{"name":"Tomorrow","rawHtml":""}]}]}`))
	require.NoError(t, err)
	assert.Empty(t, days)
}

func TestParsePages_noRawHTML(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`[]`,
		`{"members":[{"menuItems":[{"rawHtml":""}]}]}`,
		`{"hydra:member":[{"menuItems":[{"name":"Today","html":""},{"name":"Arhiv","rawHtml":null}]}]}`,
	} {
		_, err := parsePages([]byte(body))
		assert.ErrorIs(t, err, errFormat, body)
	}
}
