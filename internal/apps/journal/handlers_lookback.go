package journal

import (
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
