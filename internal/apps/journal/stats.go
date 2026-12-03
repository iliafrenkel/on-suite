package journal

import (
	"math"
	"strconv"
	"time"
)

const dayLayout = "2006-01-02"

// parseDay parses a YYYY-MM-DD day at noon UTC so day arithmetic never meets DST.
func parseDay(s string) (time.Time, bool) {
	t, err := time.ParseInLocation(dayLayout, s, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC), true
}

// addDays returns t moved by n calendar days.
func addDays(t time.Time, n int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+n, 12, 0, 0, 0, time.UTC)
}

// CurrentStreak is the run of consecutive days ending today, or ending
// yesterday when today has no entry yet. days is ascending and unique; days
// after today are ignored.
func CurrentStreak(days []string, today string) int {
	t, ok := parseDay(today)
	if !ok {
		return 0
	}
	set := make(map[string]bool, len(days))
	for _, d := range days {
		if d <= today {
			set[d] = true
		}
	}
	cur := t
	if !set[cur.Format(dayLayout)] {
		cur = addDays(cur, -1)
	}
	n := 0
	for set[cur.Format(dayLayout)] {
		n++
		cur = addDays(cur, -1)
	}
	return n
}

// LongestStreak is the longest run of consecutive days in days (ascending, unique).
func LongestStreak(days []string) int {
	best, run := 0, 0
	var prev time.Time
	for _, d := range days {
		t, ok := parseDay(d)
		if !ok {
			continue
		}
		if run > 0 && addDays(prev, 1).Equal(t) {
			run++
		} else {
			run = 1
		}
		prev = t
		best = max(best, run)
	}
	return best
}

// CalendarDay is one cell of the month grid. Cells outside the month have an
// empty Date and InMonth false.
type CalendarDay struct {
	Date                     string
	Day, Count               int
	InMonth, Today, Selected bool
}

// MonthGrid lays out the month of `month` (only its year and month are used)
// in Monday-first weeks.
func MonthGrid(month time.Time, counts map[string]int, today, selected string) [][]CalendarDay {
	first := time.Date(month.Year(), month.Month(), 1, 12, 0, 0, 0, time.UTC)
	lead := (int(first.Weekday()) + 6) % 7
	last := time.Date(month.Year(), month.Month()+1, 0, 12, 0, 0, 0, time.UTC).Day()
	rows := (lead + last + 6) / 7
	grid := make([][]CalendarDay, rows)
	for r := range grid {
		grid[r] = make([]CalendarDay, 7)
		for c := range grid[r] {
			day := r*7 + c - lead + 1
			if day < 1 || day > last {
				continue
			}
			date := addDays(first, day-1).Format(dayLayout)
			grid[r][c] = CalendarDay{
				Date: date, Day: day, Count: counts[date], InMonth: true,
				Today: date == today, Selected: date == selected,
			}
		}
	}
	return grid
}

// HeatCell is one day of the writing heatmap.
type HeatCell struct {
	Date         string
	Words, Level int
	Future, Old  bool
}

// HeatLevel buckets a day's words: 0 none, 1-99 -> 1, 100-399 -> 2, 400+ -> 3.
func HeatLevel(words int) int {
	switch {
	case words >= 400:
		return 3
	case words >= 100:
		return 2
	case words >= 1:
		return 1
	}
	return 0
}

// Heatmap returns `weeks` columns of 7 days (Mon-Sun) ending with the week
// containing today. The first weeks-26 columns are Old (hidden on phones).
func Heatmap(words map[string]int, today string, weeks int) [][]HeatCell {
	t, ok := parseDay(today)
	if !ok || weeks < 1 {
		return nil
	}
	monday := addDays(t, -((int(t.Weekday()) + 6) % 7))
	start := addDays(monday, -7*(weeks-1))
	cols := make([][]HeatCell, weeks)
	for w := range cols {
		cols[w] = make([]HeatCell, 7)
		for d := range cols[w] {
			date := addDays(start, w*7+d).Format(dayLayout)
			cell := HeatCell{Date: date, Future: date > today, Old: w < weeks-26}
			if !cell.Future {
				cell.Words = words[date]
				cell.Level = HeatLevel(cell.Words)
			}
			cols[w][d] = cell
		}
	}
	return cols
}

// MoodShare is one mood's count and rounded percentage of all counted moods.
type MoodShare struct {
	Mood, Label    string
	Count, Percent int
}

// MoodShares always returns the five moods in moods order.
func MoodShares(counts map[string]int) []MoodShare {
	total := 0
	for _, m := range moods {
		total += counts[m.Value]
	}
	out := make([]MoodShare, len(moods))
	for i, m := range moods {
		s := MoodShare{Mood: m.Value, Label: m.Label, Count: counts[m.Value]}
		if total > 0 {
			s.Percent = int(math.Round(100 * float64(s.Count) / float64(total)))
		}
		out[i] = s
	}
	return out
}

// DaysWritten counts the days in [from, to] (inclusive, YYYY-MM-DD).
func DaysWritten(days []string, from, to string) int {
	n := 0
	for _, d := range days {
		if d >= from && d <= to {
			n++
		}
	}
	return n
}

// groupDigits formats n with comma thousands separators.
func groupDigits(n int) string {
	s := strconv.Itoa(n)
	sign := ""
	if n < 0 {
		sign, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}
