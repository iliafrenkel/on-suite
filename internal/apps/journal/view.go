package journal

import (
	"html/template"
	"net/url"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/markdown"
	"github.com/iliafrenkel/on-suite/internal/platform/render"
)

// excerptRunes is how much of a long entry the timeline shows.
const excerptRunes = 280

// Card is one entry on the timeline. A short entry carries its rendered
// Body; any other carries an Excerpt of its text.
type Card struct {
	ID        int64
	Time      string
	Title     string
	Short     bool
	Body      template.HTML
	Excerpt   string
	Place     string
	Lead      int64 // the lead photo's id, 0 for none
	Tags      []string
	Mood      string
	MoodLabel string
}

// DayGroup is the entries of one local day. Continued marks a day that began
// on the previous page, so the template omits its marker.
type DayGroup struct {
	Date, Weekday, Day string
	Today, Continued   bool
	Cards              []Card
}

// MonthGroup is the days of one month. Continued omits the month kicker.
type MonthGroup struct {
	Label     string
	Continued bool
	Days      []DayGroup
}

// groupTimeline folds entries, already sorted newest first, into months and
// days. prevDate is the day the previous page ended on ("" on the first page)
// and today the local day to highlight. Card times are local.
func groupTimeline(entries []Entry, prevDate, today string) []MonthGroup {
	var months []MonthGroup
	for i, e := range entries {
		day, _ := time.ParseInLocation("2006-01-02", e.Date, time.Local)
		if day.IsZero() {
			day = e.At.In(time.Local)
		}
		label := strings.ToUpper(day.Format("January 2006"))
		newMonth := len(months) == 0 || months[len(months)-1].Label != label
		if newMonth {
			m := MonthGroup{Label: label}
			if i == 0 && prevDate != "" && len(prevDate) >= 7 && len(e.Date) >= 7 && prevDate[:7] == e.Date[:7] {
				m.Continued = true
			}
			months = append(months, m)
		}
		m := &months[len(months)-1]
		if newMonth || m.Days[len(m.Days)-1].Date != e.Date {
			d := DayGroup{
				Date:    e.Date,
				Weekday: strings.ToUpper(day.Format("Mon")),
				Day:     day.Format("02"),
				Today:   e.Date == today,
			}
			d.Continued = i == 0 && prevDate != "" && e.Date == prevDate
			m.Days = append(m.Days, d)
		}
		d := &m.Days[len(m.Days)-1]
		d.Cards = append(d.Cards, newCard(e))
	}
	return months
}

func newCard(e Entry) Card {
	c := Card{ID: e.ID, Time: e.At.In(time.Local).Format("15:04"), Title: e.Title, Tags: e.Tags, Place: e.Place, Lead: e.LeadPhoto, Mood: e.Mood, MoodLabel: MoodLabel(e.Mood)}
	if c.Short = isShort(e.Title, e.Body, e.PhotoCount); c.Short {
		c.Body = markdown.RenderSimple(e.Body)
	} else {
		c.Excerpt = markdown.TitledExcerpt(e.Body, e.Title, excerptRunes)
	}
	return c
}

// indexView is the timeline page's data. Title and Shell are for fragments,
// which have no render.Page around them.
type indexView struct {
	Title  string
	Shell  render.Shell
	Q, Tag string
	// Mood is the mood filter, "" for none; MoodLabel is its label and
	// MoodClearURL the timeline without it (the initial href; journal.js
	// keeps the clear link in step with the search box and tag select).
	Mood, MoodLabel, MoodClearURL string
	// Date is the day filter (YYYY-MM-DD, "" for none), DateLabel its text
	// and DateClearURL the timeline without it.
	Date, DateLabel, DateClearURL string
	// OnThisDay is the strip above the quick capture, nil for none.
	OnThisDay *otdView
	Tags      []string // the tags of live entries, for the filter
	Months    []MonthGroup
	// OlderURL is the next page's address, "" on the last page.
	OlderURL string
	Filtered bool
	// Error, Draft and DraftMood are a refused quick capture, what was
	// typed and which mood chip was chosen ("" for none).
	Error, Draft, DraftMood string
	// Trashed is the entry the Undo notice offers to restore, 0 for none.
	Trashed int64
	// OOB makes the quick-capture form an out-of-band swap.
	OOB bool
}

// otdView is the On This Day strip: an earlier year's entry.
type otdView struct {
	ID           int64
	Kicker, Text string
	Today        string // the local day, for the dismissal
}

// newOTD builds the strip for e.
func newOTD(e Entry, today string) *otdView {
	text := e.Title
	if text == "" {
		text = markdown.Excerpt(e.Body, 160)
	}
	kicker := "On this day"
	if d, err := time.ParseInLocation("2006-01-02", e.Date, time.Local); err == nil {
		kicker += " · " + d.Format("2 Jan 2006")
	}
	return &otdView{ID: e.ID, Kicker: kicker, Text: text, Today: today}
}

// timelineURL is the timeline's address with the given filters; pass "" to
// leave one off.
func timelineURL(q, tag, mood, date string) string {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if mood != "" {
		v.Set("mood", mood)
	}
	if date != "" {
		v.Set("date", date)
	}
	if len(v) == 0 {
		return "/journal/"
	}
	return "/journal/?" + v.Encode()
}

// olderURL is the address of the page after the one ending at last.
func olderURL(q, tag, mood, date string, last Entry) string {
	v := url.Values{"before": {itoa(last.ID)}, "day": {last.Date}}
	if q != "" {
		v.Set("q", q)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if mood != "" {
		v.Set("mood", mood)
	}
	if date != "" {
		v.Set("date", date)
	}
	return "/journal/?" + v.Encode()
}
