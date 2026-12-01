package journal

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func melbourne(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParseUsesTheLocalDay(t *testing.T) {
	loc := melbourne(t)
	got, err := EntryInput{Body: "x", Date: "2026-12-01", Time: "00:10"}.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 30, 13, 10, 0, 0, time.UTC); !got.At.Equal(want) || got.At.Location() != time.UTC {
		t.Errorf("At = %v, want %v in UTC", got.At, want)
	}
	if got.Date != "2026-12-01" {
		t.Errorf("Date = %q", got.Date)
	}
	late, err := EntryInput{Body: "x", Date: "2026-12-01", Time: "23:50"}.Parse(loc)
	if err != nil || late.Date != "2026-12-01" {
		t.Errorf("late = %+v, %v", late, err)
	}
}

func TestEntryDateFollowsTheLocation(t *testing.T) {
	at := time.Date(2026, 11, 30, 13, 10, 0, 0, time.UTC)
	if got := entryDate(at, melbourne(t)); got != "2026-12-01" {
		t.Errorf("Melbourne = %q", got)
	}
	if got := entryDate(at, time.UTC); got != "2026-11-30" {
		t.Errorf("UTC = %q", got)
	}
}

func TestParseRejects(t *testing.T) {
	loc := melbourne(t)
	ok := EntryInput{Body: "x", Date: "2026-12-01", Time: "10:00"}
	cases := []struct {
		name, field string
		mod         func(*EntryInput)
	}{
		{"empty body", "body", func(in *EntryInput) { in.Body = "" }},
		{"blank body", "body", func(in *EntryInput) { in.Body = " \n\t " }},
		{"long title", "title", func(in *EntryInput) { in.Title = strings.Repeat("a", 201) }},
		{"long body", "body", func(in *EntryInput) { in.Body = strings.Repeat("a", 100001) }},
		{"impossible date", "date", func(in *EntryInput) { in.Date = "2026-02-30" }},
		{"junk date", "date", func(in *EntryInput) { in.Date = "nope" }},
		{"empty date", "date", func(in *EntryInput) { in.Date = "" }},
		{"bad time", "time", func(in *EntryInput) { in.Time = "25:00" }},
		{"empty time", "time", func(in *EntryInput) { in.Time = "" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := ok
			c.mod(&in)
			_, err := in.Parse(loc)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Fields[c.field] == "" {
				t.Errorf("Fields = %v, want %q", ve, c.field)
			}
		})
	}
	t.Run("all at once", func(t *testing.T) {
		_, err := EntryInput{Title: strings.Repeat("a", 201), Date: "x", Time: "y"}.Parse(loc)
		var ve *ValidationError
		if !errors.As(err, &ve) || len(ve.Fields) != 4 {
			t.Errorf("Fields = %v, want all four", ve)
		}
	})
	t.Run("exact limits pass", func(t *testing.T) {
		in := ok
		in.Title = strings.Repeat("é", 200)
		in.Body = strings.Repeat("é", 100000)
		if _, err := in.Parse(loc); err != nil {
			t.Errorf("err = %v", err)
		}
	})
}

func TestNormalize(t *testing.T) {
	got := EntryInput{Title: "  T  ", Body: "\r\n a\r\n\r\nb \r\n"}.Normalize()
	if got.Title != "T" || got.Body != "a\n\nb" {
		t.Errorf("got %q %q", got.Title, got.Body)
	}
}

func TestParseCountsWords(t *testing.T) {
	got, err := EntryInput{Body: "one two\nthree", Date: "2026-12-01", Time: "10:00", Tags: "#A, b"}.Parse(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if got.Words != 3 {
		t.Errorf("Words = %d", got.Words)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "a" {
		t.Errorf("Tags = %v", got.Tags)
	}
}

func TestIsShort(t *testing.T) {
	if !isShort("", strings.Repeat("a", 400), 0) {
		t.Error("400 runes should be short")
	}
	if isShort("", strings.Repeat("a", 401), 0) {
		t.Error("401 runes should not be short")
	}
	if isShort("T", "hi", 0) {
		t.Error("titled entry should not be short")
	}
	if !isShort("", strings.Repeat("ש", 400), 0) {
		t.Error("400 Hebrew runes should be short")
	}
	if isShort("", "hi", 1) {
		t.Error("an entry with a photo should not be short")
	}
}

func TestParsePlace(t *testing.T) {
	loc := melbourne(t)
	in := func(place, lat, lng string) EntryInput {
		return EntryInput{Body: "x", Date: "2026-12-01", Time: "10:00", Place: place, Lat: lat, Lng: lng}
	}
	if _, err := in(strings.Repeat("é", 121), "", "").Parse(loc); !hasField(err, "place") {
		t.Errorf("121-rune place: err = %v, want a place error", err)
	}
	if _, err := in(strings.Repeat("é", 120), "", "").Parse(loc); err != nil {
		t.Errorf("120-rune place: %v", err)
	}
	got, err := in("  Home  ", "", "").Parse(loc)
	if err != nil || got.Place != "Home" || got.Lat != nil || got.Lng != nil {
		t.Errorf("Home = %+v, %v", got, err)
	}
	got, err = in("", "-37.8136", "144.9631").Parse(loc)
	if err != nil || got.Lat == nil || got.Lng == nil || *got.Lat != -37.8136 || *got.Lng != 144.9631 {
		t.Errorf("Melbourne = %+v, %v", got, err)
	}
	got, err = in("", "0", "0").Parse(loc)
	if err != nil || got.Lat == nil || got.Lng == nil || *got.Lat != 0 || *got.Lng != 0 {
		t.Errorf("zero = %+v, %v", got, err)
	}
	for _, c := range [][2]string{{"48.8", ""}, {"abc", "2"}, {"91", "0"}, {"0", "-181"}, {"NaN", "0"}, {"48,85", "2"}} {
		_, err := in("", c[0], c[1]).Parse(loc)
		var verr *ValidationError
		if !errors.As(err, &verr) || verr.Fields["coords"] != "Those coordinates don't look right." {
			t.Errorf("coords %q: err = %v", c, err)
		}
	}
}

func TestParsePhotos(t *testing.T) {
	in := EntryInput{Body: "x", Date: "2026-12-01", Time: "10:00"}
	for i := int64(1); i <= 10; i++ {
		in.Photos = append(in.Photos, PhotoInput{ID: i, Caption: "  cap  "})
	}
	got, err := in.Parse(time.UTC)
	if err != nil || len(got.Photos) != 10 || got.Photos[0].Caption != "cap" || got.Photos[9].ID != 10 {
		t.Fatalf("ten photos = %+v, %v", got.Photos, err)
	}

	in.Photos = append(in.Photos, PhotoInput{ID: 11})
	_, err = in.Parse(time.UTC)
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields["photos"] != "An entry can have up to 10 photos." {
		t.Errorf("eleven photos: err = %v", err)
	}

	in.Photos = []PhotoInput{{ID: 1, Caption: strings.Repeat("é", 200)}}
	if _, err := in.Parse(time.UTC); err != nil {
		t.Errorf("200-rune caption: %v", err)
	}
	in.Photos = []PhotoInput{{ID: 1, Caption: strings.Repeat("é", 201)}}
	_, err = in.Parse(time.UTC)
	if !errors.As(err, &verr) || verr.Fields["photos"] != "Keep captions to 200 characters or fewer." {
		t.Errorf("201-rune caption: err = %v", err)
	}
}

func hasField(err error, field string) bool {
	var verr *ValidationError
	return errors.As(err, &verr) && verr.Fields[field] != ""
}

func TestParseMood(t *testing.T) {
	for _, m := range []string{"great", "good", "steady", "low", "rough", ""} {
		got, err := EntryInput{Body: "x", Date: "2026-12-01", Time: "09:00", Mood: m}.Parse(time.UTC)
		if err != nil || got.Mood != m {
			t.Errorf("mood %q: Mood = %q, err = %v", m, got.Mood, err)
		}
	}
	for _, m := range []string{"happy", "GREAT", " good"} {
		_, err := EntryInput{Body: "x", Date: "2026-12-01", Time: "09:00", Mood: m}.Parse(time.UTC)
		if !hasField(err, "mood") {
			t.Errorf("mood %q: err = %v, want a mood error", m, err)
		}
	}
}
