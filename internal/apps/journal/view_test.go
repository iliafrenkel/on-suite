package journal

import (
	"strings"
	"testing"
	"time"
)

// local builds an entry at a local wall-clock time, with its local day.
func local(id int64, y int, mo time.Month, d, h, m int, title, body string) Entry {
	at := time.Date(y, mo, d, h, m, 0, 0, time.Local)
	return Entry{ID: id, Title: title, Body: body, At: at.UTC(), Date: at.Format("2006-01-02")}
}

func TestGroupTimeline(t *testing.T) {
	long := strings.Repeat("word ", 120)
	entries := []Entry{
		local(3, 2026, 12, 1, 21, 10, "", "Evening *chess*."),
		local(2, 2026, 12, 1, 7, 42, "", "Pillow fort."),
		local(1, 2026, 11, 28, 16, 5, "A day by the sea", long),
	}
	entries[0].Tags = []string{"chess"}

	got := groupTimeline(entries, "", "2026-12-01")
	if len(got) != 2 {
		t.Fatalf("months = %d, want 2", len(got))
	}
	if got[0].Label != "DECEMBER 2026" || got[1].Label != "NOVEMBER 2026" {
		t.Errorf("labels = %q, %q", got[0].Label, got[1].Label)
	}
	day := got[0].Days[0]
	if day.Date != "2026-12-01" || day.Weekday != "TUE" || day.Day != "01" || !day.Today {
		t.Errorf("day = %+v", day)
	}
	if len(day.Cards) != 2 || day.Cards[0].ID != 3 || day.Cards[1].ID != 2 {
		t.Fatalf("cards = %+v", day.Cards)
	}
	c := day.Cards[0]
	if c.Time != "21:10" || !c.Short || !strings.Contains(string(c.Body), "<em>chess</em>") || c.Excerpt != "" {
		t.Errorf("short card = %+v", c)
	}
	if len(c.Tags) != 1 || c.Tags[0] != "chess" {
		t.Errorf("tags = %v", c.Tags)
	}
	if got[1].Days[0].Today {
		t.Error("28 Nov marked today")
	}
	l := got[1].Days[0].Cards[0]
	if l.Short || l.Body != "" || l.Title != "A day by the sea" || l.Excerpt == "" {
		t.Errorf("long card = %+v", l)
	}
}

func TestGroupTimelineContinuesAcrossPages(t *testing.T) {
	entries := []Entry{
		local(2, 2026, 12, 1, 7, 42, "", "a"),
		local(1, 2026, 11, 28, 7, 42, "", "b"),
	}
	got := groupTimeline(entries, "2026-12-01", "")
	if !got[0].Continued || !got[0].Days[0].Continued {
		t.Errorf("same day: month %v day %v, want both continued", got[0].Continued, got[0].Days[0].Continued)
	}
	if got[1].Continued {
		t.Error("November is a new month")
	}
	got = groupTimeline(entries, "2026-12-03", "")
	if !got[0].Continued || got[0].Days[0].Continued {
		t.Errorf("same month: month %v day %v, want month only", got[0].Continued, got[0].Days[0].Continued)
	}
	got = groupTimeline(entries, "", "")
	if got[0].Continued || got[0].Days[0].Continued {
		t.Error("first page continues nothing")
	}
}

func TestCardWithPhotoIsNotShort(t *testing.T) {
	e := local(1, 2026, 12, 1, 9, 0, "", "Twenty runes exactly")
	if c := newCard(e); !c.Short {
		t.Fatal("a short entry without photos should be short")
	}
	e.PhotoCount = 1
	if c := newCard(e); c.Short || c.Excerpt == "" {
		t.Errorf("card with a photo = %+v, want not short, with an excerpt", c)
	}
}

func TestDaysLeftLabel(t *testing.T) {
	for days, want := range map[int]string{0: "Deleted forever today", 1: "Deleted forever in 1 day", 20: "Deleted forever in 20 days"} {
		if got := daysLeftLabel(days); got != want {
			t.Errorf("daysLeftLabel(%d) = %q, want %q", days, got, want)
		}
	}
}
