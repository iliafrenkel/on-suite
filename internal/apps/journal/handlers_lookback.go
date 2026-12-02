package journal

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// monthLayout is the calendar's ?month= value.
const monthLayout = "2006-01"

// CalendarView is the calendar page's data.
type CalendarView struct {
	Heading    string // "November 2026"
	Prev, Next string // ?month= links
	Weekdays   []string
	Grid       [][]CalCell
	Selected   bool
	Kicker     string // "SATURDAY 28 NOVEMBER"
	Cards      []Card
	MonthParam string
}

// CalCell is a grid cell with its link and accessible label.
type CalCell struct {
	CalendarDay
	URL, Label string
}

// calCells adds each in-month day's link and aria-label.
func calCells(grid [][]CalendarDay) [][]CalCell {
	out := make([][]CalCell, len(grid))
	for i, row := range grid {
		out[i] = make([]CalCell, len(row))
		for j, d := range row {
			c := CalCell{CalendarDay: d}
			if d.InMonth {
				t, _ := parseDay(d.Date)
				c.URL = calendarURL(d.Date[:7], d.Date)
				n := "no entries"
				switch d.Count {
				case 0:
				case 1:
					n = "1 entry"
				default:
					n = strconv.Itoa(d.Count) + " entries"
				}
				c.Label = t.Format("2 January 2006") + ", " + n
			}
			out[i][j] = c
		}
	}
	return out
}

// calendarURL is the calendar's address for a month and optional day.
func calendarURL(month, date string) string {
	u := "/journal/calendar?month=" + month
	if date != "" {
		u += "&date=" + date
	}
	return u
}

// calendar is the month grid with the selected day's entries (J4).
func (a *App) calendar(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	qs := r.URL.Query()
	today := a.today()
	now, _ := parseDay(today)

	date := ""
	if d, ok := parseDay(qs.Get("date")); ok {
		date = d.Format(dayLayout)
	}
	month := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.UTC)
	if m, err := time.Parse(monthLayout, qs.Get("month")); err == nil {
		month = time.Date(m.Year(), m.Month(), 1, 12, 0, 0, 0, time.UTC)
	} else if date != "" {
		d, _ := parseDay(date)
		month = time.Date(d.Year(), d.Month(), 1, 12, 0, 0, 0, time.UTC)
	}
	if date != "" && !strings.HasPrefix(date, month.Format(monthLayout)) {
		date = ""
	}

	from := month.Format(dayLayout)
	to := time.Date(month.Year(), month.Month()+1, 0, 12, 0, 0, 0, time.UTC).Format(dayLayout)
	counts, err := a.store.DayCounts(r.Context(), userID, from, to)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v := CalendarView{
		Heading:  month.Format("January 2006"),
		Prev:     calendarURL(time.Date(month.Year(), month.Month()-1, 1, 12, 0, 0, 0, time.UTC).Format(monthLayout), ""),
		Next:     calendarURL(time.Date(month.Year(), month.Month()+1, 1, 12, 0, 0, 0, time.UTC).Format(monthLayout), ""),
		Weekdays: []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
		Grid:     calCells(MonthGrid(month, counts, today, date)),
	}
	v.MonthParam = month.Format(monthLayout)
	if date != "" {
		d, _ := parseDay(date)
		v.Selected = true
		v.Kicker = strings.ToUpper(d.Format("Monday 2 January"))
		entries, _, err := a.store.List(r.Context(), userID, ListFilter{Date: date, Limit: 200})
		if err != nil {
			a.fail(w, r, err)
			return
		}
		for _, e := range entries {
			v.Cards = append(v.Cards, newCard(e))
		}
	}
	page := a.deps.Page(r, "Calendar")
	page.Data = v
	if err := a.deps.Render.Page(w, http.StatusOK, "journal/calendar", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// StatsView is the stats page's data.
type StatsView struct {
	Streak, Longest, MonthDays, Entries, Words string
	MonthName                                  string
	Columns                                    [][]HeatCell
	HeatLabel                                  string // aria-label
	FirstLong, FirstShort, Last                string // month labels
	Mood30, MoodAll                            []MoodShare
	Has30, HasAll                              bool
	Encourage                                  string
}

// heatTitle is a cell's hover text, "Tue 1 Dec 2026 · 120 words".
func heatTitle(c HeatCell) string {
	t, _ := parseDay(c.Date)
	w := strconv.Itoa(c.Words) + " words"
	if c.Words == 1 {
		w = "1 word"
	}
	return t.Format("Mon 2 Jan 2006") + " · " + w
}

// Title is the cell's hover text, for the template.
func (c HeatCell) Title() string { return heatTitle(c) }

// heatLabel is the heatmap's accessible summary.
func heatLabel(n int) string {
	unit := " days written"
	if n == 1 {
		unit = " day written"
	}
	return "Writing activity, last 12 months: " + strconv.Itoa(n) + unit
}

func hasMoods(m []MoodShare) bool {
	for _, s := range m {
		if s.Count > 0 {
			return true
		}
	}
	return false
}

// statsFacts is what the Stats page and the journal_stats tool both report,
// read once so the two agree.
type statsFacts struct {
	Today  string
	Now    time.Time // Today at noon UTC, for day arithmetic
	From30 string    // first day of the last 30
	// Days are the days with entries up to today, ascending; Words their words.
	Days       []string
	Words      map[string]int
	Totals     EntryTotals
	M30, MAll  map[string]int
	MonthStart string
	YearStart  string
}

// loadStats reads userID's streak days, totals and mood counts as of the
// store clock's local day. Future-dated and trashed entries never count.
func (a *App) loadStats(ctx context.Context, userID int64) (statsFacts, error) {
	today := a.today()
	now, _ := parseDay(today)
	f := statsFacts{Today: today, Now: now, From30: addDays(now, -29).Format(dayLayout)}
	f.MonthStart = now.Format(monthLayout) + "-01"
	f.YearStart = now.Format("2006") + "-01-01"
	dw, err := a.store.DailyWords(ctx, userID)
	if err != nil {
		return f, err
	}
	if f.Totals, err = a.store.EntryTotals(ctx, userID, today); err != nil {
		return f, err
	}
	if f.M30, err = a.store.MoodCounts(ctx, userID, f.From30, today); err != nil {
		return f, err
	}
	if f.MAll, err = a.store.MoodCounts(ctx, userID, "", today); err != nil {
		return f, err
	}
	f.Words = make(map[string]int, len(dw))
	for _, d := range dw {
		if d.Date > today {
			continue
		}
		f.Days = append(f.Days, d.Date)
		f.Words[d.Date] = d.Words
	}
	return f, nil
}

// stats is the streaks, totals, heatmap and mood page (J4).
func (a *App) stats(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	f, err := a.loadStats(r.Context(), userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	today, now, from30, days, totals, m30, mAll := f.Today, f.Now, f.From30, f.Days, f.Totals, f.M30, f.MAll
	cols := Heatmap(f.Words, today, 52)
	first, _ := parseDay(cols[0][0].Date)
	first26, _ := parseDay(cols[26][0].Date)
	written := DaysWritten(days, f.MonthStart, today)

	v := StatsView{
		Streak:     groupDigits(CurrentStreak(days, today)),
		Longest:    groupDigits(LongestStreak(days)),
		MonthDays:  groupDigits(written),
		MonthName:  now.Format("January"),
		Entries:    groupDigits(totals.Entries),
		Words:      groupDigits(totals.Words),
		Columns:    cols,
		HeatLabel:  heatLabel(DaysWritten(days, cols[0][0].Date, today)),
		FirstLong:  strings.ToUpper(first.Format("Jan 2006")),
		FirstShort: strings.ToUpper(first26.Format("Jan 2006")),
		Last:       strings.ToUpper(now.Format("Jan 2006")),
		Mood30:     MoodShares(m30),
		MoodAll:    MoodShares(mAll),
	}
	v.Has30, v.HasAll = hasMoods(v.Mood30), hasMoods(v.MoodAll)
	n30 := DaysWritten(days, from30, today)
	switch {
	case n30 == 0:
		v.Encourage = "Nothing in the last 30 days — today is a good day to start."
	default:
		v.Encourage = "You wrote on " + strconv.Itoa(n30) + " of the last 30 days."
	}
	page := a.deps.Page(r, "Stats")
	page.Data = v
	if err := a.deps.Render.Page(w, http.StatusOK, "journal/stats", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}
