package journal

import (
	"reflect"
	"testing"
	"time"
)

func TestCurrentStreak(t *testing.T) {
	today := "2026-12-02"
	cases := []struct {
		name string
		days []string
		want int
	}{
		{"today plus 3 before", []string{"2026-11-29", "2026-11-30", "2026-12-01", "2026-12-02"}, 4},
		{"yesterday written, today not", []string{"2026-11-29", "2026-11-30", "2026-12-01"}, 3},
		{"last entry two days ago", []string{"2026-11-29", "2026-11-30"}, 0},
		{"tomorrow ignored", []string{"2026-12-01", "2026-12-02", "2026-12-03"}, 2},
		{"empty", nil, 0},
	}
	for _, c := range cases {
		if got := CurrentStreak(c.days, today); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestLongestStreak(t *testing.T) {
	cases := []struct {
		name string
		days []string
		want int
	}{
		{"gap", []string{"2026-11-01", "2026-11-02", "2026-11-03", "2026-11-05", "2026-11-06"}, 3},
		{"year end", []string{"2025-12-30", "2025-12-31", "2026-01-01"}, 3},
		{"leap day", []string{"2024-02-28", "2024-02-29", "2024-03-01"}, 3},
		{"empty", nil, 0},
	}
	for _, c := range cases {
		if got := LongestStreak(c.days); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestMonthGrid(t *testing.T) {
	nov := time.Date(2026, 11, 15, 9, 0, 0, 0, time.Local)
	g := MonthGrid(nov, map[string]int{"2026-11-10": 3}, "2026-11-05", "2026-11-10")
	if len(g) != 6 {
		t.Fatalf("rows = %d, want 6", len(g))
	}
	for i := 0; i < 6; i++ {
		if g[0][i].InMonth || g[0][i].Date != "" {
			t.Errorf("cell %d should be outside the month: %+v", i, g[0][i])
		}
	}
	if g[0][6].Date != "2026-11-01" || !g[0][6].InMonth || g[0][6].Day != 1 {
		t.Errorf("first cell = %+v", g[0][6])
	}
	var found, today bool
	for _, w := range g {
		if len(w) != 7 {
			t.Fatalf("week len = %d", len(w))
		}
		for _, c := range w {
			if c.Date == "2026-11-10" {
				found = c.Count == 3 && c.Selected && !c.Today
			}
			if c.Date == "2026-11-05" {
				today = c.Today && !c.Selected && c.Count == 0
			}
		}
	}
	if !found || !today {
		t.Errorf("counts/today/selected misplaced: found=%v today=%v", found, today)
	}

	count := func(g [][]CalendarDay) int {
		n := 0
		for _, w := range g {
			for _, c := range w {
				if c.InMonth {
					n++
				}
			}
		}
		return n
	}
	if n := count(MonthGrid(time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC), nil, "", "")); n != 29 {
		t.Errorf("Feb 2028 in-month cells = %d, want 29", n)
	}
	feb := MonthGrid(time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), nil, "", "")
	if len(feb) != 4 {
		t.Errorf("Feb 2027 rows = %d, want 4", len(feb))
	}
	if feb[0][0].Date != "2027-02-01" {
		t.Errorf("Feb 2027 first = %+v", feb[0][0])
	}
}

func TestHeatmap(t *testing.T) {
	h := Heatmap(map[string]int{"2026-12-02": 120}, "2026-12-02", 52)
	if len(h) != 52 {
		t.Fatalf("columns = %d", len(h))
	}
	for i, col := range h {
		if len(col) != 7 {
			t.Fatalf("column %d len = %d", i, len(col))
		}
		if (i < 26) != col[0].Old {
			t.Errorf("column %d Old = %v", i, col[0].Old)
		}
	}
	last := h[51]
	if last[0].Date != "2026-11-30" {
		t.Errorf("last Monday = %s", last[0].Date)
	}
	for i, c := range last {
		if want := i >= 3; c.Future != want {
			t.Errorf("last[%d] Future = %v, want %v", i, c.Future, want)
		}
	}
	if last[2].Date != "2026-12-02" || last[2].Words != 120 || last[2].Level != 2 {
		t.Errorf("today cell = %+v", last[2])
	}
	for words, want := range map[int]int{0: 0, 1: 1, 99: 1, 100: 2, 399: 2, 400: 3} {
		if got := HeatLevel(words); got != want {
			t.Errorf("HeatLevel(%d) = %d, want %d", words, got, want)
		}
	}
}

func TestMoodShares(t *testing.T) {
	got := MoodShares(map[string]int{"good": 12, "great": 7, "steady": 5, "low": 2, "rough": 1})
	want := []MoodShare{
		{"great", "Great", 7, 26},
		{"good", "Good", 12, 44},
		{"steady", "Steady", 5, 19},
		{"low", "Low", 2, 7},
		{"rough", "Rough", 1, 4},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	empty := MoodShares(nil)
	if len(empty) != 5 {
		t.Fatalf("empty len = %d", len(empty))
	}
	for i, s := range empty {
		if s.Mood != moods[i].Value || s.Count != 0 || s.Percent != 0 {
			t.Errorf("empty[%d] = %+v", i, s)
		}
	}
}

func TestDaysWritten(t *testing.T) {
	days := []string{"2026-11-01", "2026-11-15", "2026-11-30", "2026-12-01"}
	if got := DaysWritten(days, "2026-11-01", "2026-11-30"); got != 3 {
		t.Errorf("got %d, want 3", got)
	}
	if got := DaysWritten(days, "2026-12-02", "2026-12-31"); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestGroupDigits(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 52407: "52,407", -1200: "-1,200", 1234567: "1,234,567"} {
		if got := groupDigits(n); got != want {
			t.Errorf("groupDigits(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestHeatmapFutureDaysStayBlank(t *testing.T) {
	h := Heatmap(map[string]int{"2026-12-03": 500, "2026-12-02": 50}, "2026-12-02", 52)
	c := h[51][3]
	if c.Date != "2026-12-03" || !c.Future || c.Words != 0 || c.Level != 0 {
		t.Errorf("future cell = %+v", c)
	}
	if h[51][2].Words != 50 || h[51][2].Level != 1 {
		t.Errorf("today cell = %+v", h[51][2])
	}
}
