package journal

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxTitleRunes   = 200
	maxBodyRunes    = 100000
	shortRunes      = 400
	maxPlaceRunes   = 120
	maxCaptionRunes = 200
)

// EntryInput is an entry as typed in a form: raw strings. Date is
// YYYY-MM-DD, Time is HH:MM and Tags is comma-separated. Lat and Lng are
// decimal degrees, both blank or both set. Photos are the composer's
// photos in order, with their captions.
type EntryInput struct {
	Title, Body, Date, Time, Tags, Place, Lat, Lng, Mood string
	Photos                                               []PhotoInput
}

// FieldErrors maps a form field name (title, body, date, time, place, coords, photos, mood) to the
// message shown next to it.
type FieldErrors map[string]string

// ValidationError is ErrInvalid with a message per form field, so a
// handler can re-render the form with each message next to its field.
// It mirrors ON Focus's own ValidationError.
type ValidationError struct{ Fields FieldErrors }

func (e *ValidationError) Error() string { return "journal: invalid entry" }

func (e *ValidationError) Unwrap() error { return ErrInvalid }

// EntryFields is a validated entry: what the store writes.
type EntryFields struct {
	Title, Body string
	Mood        string
	At          time.Time // UTC
	Date        string    // the local day of At, YYYY-MM-DD
	Tags        []string
	Words       int
	Place       string
	Lat, Lng    *float64 // both or neither; 0 is a real coordinate
	Photos      []PhotoInput
}

// Normalize trims the title, place, coordinates, captions and body and turns
// \r\n into \n. The body keeps its inner newlines. Mood is left as posted:
// the chips post exact values.
func (in EntryInput) Normalize() EntryInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Place = strings.TrimSpace(in.Place)
	in.Lat, in.Lng = strings.TrimSpace(in.Lat), strings.TrimSpace(in.Lng)
	in.Body = strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	if in.Photos != nil {
		photos := make([]PhotoInput, len(in.Photos))
		for i, p := range in.Photos {
			photos[i] = PhotoInput{ID: p.ID, Caption: strings.TrimSpace(p.Caption)}
		}
		in.Photos = photos
	}
	return in
}

// Parse normalizes and validates the input, reading Date and Time in loc.
// Empty Date or Time is an error here; handlers fill in the defaults. A
// *ValidationError lists every bad field at once.
func (in EntryInput) Parse(loc *time.Location) (EntryFields, error) {
	in = in.Normalize()
	errs := FieldErrors{}
	if n := utf8.RuneCountInString(in.Title); n > maxTitleRunes {
		errs["title"] = fmt.Sprintf("Keep the title to %d characters or fewer.", maxTitleRunes)
	}
	switch n := utf8.RuneCountInString(in.Body); {
	case n == 0:
		errs["body"] = "Write something first."
	case n > maxBodyRunes:
		errs["body"] = fmt.Sprintf("Keep the entry to %d characters or fewer.", maxBodyRunes)
	}
	if _, err := time.ParseInLocation("2006-01-02", in.Date, loc); err != nil {
		errs["date"] = "Pick a valid date."
	}
	if _, err := time.ParseInLocation("15:04", in.Time, loc); err != nil {
		errs["time"] = "Pick a valid time."
	}
	if utf8.RuneCountInString(in.Place) > maxPlaceRunes {
		errs["place"] = fmt.Sprintf("Keep the place to %d characters or fewer.", maxPlaceRunes)
	}
	lat, lng, ok := parseCoords(in.Lat, in.Lng)
	if !ok {
		errs["coords"] = "Those coordinates don't look right."
	}
	if len(in.Photos) > maxPhotos {
		errs["photos"] = fmt.Sprintf("An entry can have up to %d photos.", maxPhotos)
	} else {
		for _, p := range in.Photos {
			if utf8.RuneCountInString(p.Caption) > maxCaptionRunes {
				errs["photos"] = fmt.Sprintf("Keep captions to %d characters or fewer.", maxCaptionRunes)
				break
			}
		}
	}
	if !validMood(in.Mood) {
		errs["mood"] = "Pick one of the moods."
	}
	if len(errs) > 0 {
		return EntryFields{}, &ValidationError{Fields: errs}
	}
	// Both parts parsed, so this cannot fail.
	local, _ := time.ParseInLocation("2006-01-02 15:04", in.Date+" "+in.Time, loc)
	at := local.UTC()
	return EntryFields{
		Title:  in.Title,
		Mood:   in.Mood,
		Body:   in.Body,
		At:     at,
		Date:   entryDate(at, loc),
		Tags:   ParseTags(in.Tags),
		Words:  wordCount(in.Body),
		Place:  in.Place,
		Lat:    lat,
		Lng:    lng,
		Photos: in.Photos,
	}, nil
}

// parseCoords reads a trimmed latitude and longitude. Both blank is no
// coordinates (nil, nil, true); one blank, a non-number, a non-finite or an
// out-of-range value is not ok.
func parseCoords(latS, lngS string) (lat, lng *float64, ok bool) {
	if latS == "" && lngS == "" {
		return nil, nil, true
	}
	la, err1 := strconv.ParseFloat(latS, 64)
	ln, err2 := strconv.ParseFloat(lngS, 64)
	if err1 != nil || err2 != nil ||
		math.IsNaN(la) || math.IsInf(la, 0) || math.IsNaN(ln) || math.IsInf(ln, 0) ||
		la < -90 || la > 90 || ln < -180 || ln > 180 {
		return nil, nil, false
	}
	return &la, &ln, true
}

// entryDate is the day at falls on in loc, as YYYY-MM-DD.
func entryDate(at time.Time, loc *time.Location) string {
	return at.In(loc).Format("2006-01-02")
}

// wordCount counts whitespace-separated words, Markdown markers included:
// cheap, and good enough for the footer.
func wordCount(body string) int { return len(strings.Fields(body)) }

// isShort reports whether an entry shows in full on the timeline: no title,
// no photos and a body of at most 400 runes.
func isShort(title, body string, photos int) bool {
	return title == "" && photos == 0 && utf8.RuneCountInString(body) <= shortRunes
}
