package journal_test

import (
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

func TestReadExifOrientation(t *testing.T) {
	base := quadrantJPEG(t, 16, 16)
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for o := 1; o <= 8; o++ {
			got := journal.ReadExif(withExif(t, base, exifSpec{Order: order, Orientation: o}), time.UTC)
			if got.Orientation != o {
				t.Errorf("%v orientation %d: got %d", order, o, got.Orientation)
			}
		}
		if got := journal.ReadExif(withExif(t, base, exifSpec{Order: order, Orientation: 9}), time.UTC); got.Orientation != 0 {
			t.Errorf("%v orientation 9: got %d, want 0", order, got.Orientation)
		}
	}
}

func TestReadExifTakenAt(t *testing.T) {
	loc, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	data := withExif(t, quadrantJPEG(t, 16, 16), exifSpec{Taken: "2026:11:30 18:40:05"})
	got := journal.ReadExif(data, loc)
	want := time.Date(2026, 11, 30, 18, 40, 5, 0, loc).UTC()
	if got.TakenAt == nil || !got.TakenAt.Equal(want) || got.TakenAt.Location() != time.UTC {
		t.Errorf("TakenAt = %v, want %v", got.TakenAt, want)
	}
}

func TestReadExifGPS(t *testing.T) {
	lat := [3][2]uint32{{48, 1}, {51, 1}, {238, 10}}
	lng := [3][2]uint32{{2, 1}, {21, 1}, {799, 100}}
	base := quadrantJPEG(t, 16, 16)
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		got := journal.ReadExif(withExif(t, base, exifSpec{Order: order, Lat: lat, Lng: lng, LatRef: "N", LngRef: "E"}), time.UTC)
		if got.Lat == nil || got.Lng == nil {
			t.Fatalf("missing coordinates: %+v", got)
		}
		if math.Abs(*got.Lat-48.856611) > 1e-6 || math.Abs(*got.Lng-2.352219) > 1e-6 {
			t.Errorf("got %v, %v", *got.Lat, *got.Lng)
		}
		got = journal.ReadExif(withExif(t, base, exifSpec{Order: order, Lat: lat, Lng: lng, LatRef: "S", LngRef: "W"}), time.UTC)
		if got.Lat == nil || got.Lng == nil || *got.Lat >= 0 || *got.Lng >= 0 {
			t.Errorf("S/W not negative: %+v", got)
		}
	}
}

func TestReadExifGPSOutOfRange(t *testing.T) {
	base := quadrantJPEG(t, 16, 16)
	got := journal.ReadExif(withExif(t, base, exifSpec{
		Lat: [3][2]uint32{{95, 1}, {0, 1}, {0, 1}}, Lng: [3][2]uint32{{2, 1}, {21, 1}, {0, 1}},
		LatRef: "N", LngRef: "E",
	}), time.UTC)
	if got.Lat != nil || got.Lng == nil {
		t.Errorf("95N: got %+v", got)
	}
	got = journal.ReadExif(withExif(t, base, exifSpec{
		Lat: [3][2]uint32{{0, 1}, {0, 1}, {0, 1}}, Lng: [3][2]uint32{{181, 1}, {0, 1}, {0, 1}},
		LatRef: "N", LngRef: "W",
	}), time.UTC)
	if got.Lat == nil || *got.Lat != 0 || got.Lng != nil {
		t.Errorf("181W: got %+v", got)
	}
}

func TestReadExifMalformed(t *testing.T) {
	base := quadrantJPEG(t, 16, 16)
	good := withExif(t, base, exifSpec{Orientation: 6, Taken: "2026:11:30 18:40:05"})
	empty := journal.Exif{}

	// check compares what survives: the entries that do fit are still read,
	// everything else is dropped without a panic.
	check := func(name string, data []byte, want journal.Exif) {
		t.Helper()
		got := journal.ReadExif(data, time.UTC)
		if got.Orientation != want.Orientation || (got.TakenAt == nil) != (want.TakenAt == nil) || got.Lat != nil || got.Lng != nil {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
	check("empty", nil, empty)
	check("png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"), empty)
	check("no APP1", base, empty)
	check("APP1 cut short", good[:20], empty)

	// IFD0 offset past the end of the TIFF data (bytes 4..8 of the TIFF header,
	// which starts after SOI(2) + marker(2) + length(2) + "Exif\0\0"(6)).
	badOff := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(badOff[12+4:], 0x7fffffff)
	check("IFD offset past end", badOff, empty)

	// Entry count of 65535.
	manyEntries := append([]byte{}, good...)
	binary.LittleEndian.PutUint16(manyEntries[12+8:], 65535)
	check("entry count 65535", manyEntries, journal.Exif{Orientation: 6, TakenAt: &time.Time{}})

	// GPS denominator of zero keeps orientation.
	zeroDen := withExif(t, base, exifSpec{
		Orientation: 3,
		Lat:         [3][2]uint32{{48, 0}, {51, 1}, {1, 1}}, Lng: [3][2]uint32{{2, 1}, {21, 1}, {1, 1}},
		LatRef: "N", LngRef: "E",
	})
	got := journal.ReadExif(zeroDen, time.UTC)
	if got.Orientation != 3 || got.Lat != nil || got.Lng == nil {
		t.Errorf("zero denominator: got %+v", got)
	}
}

func FuzzReadExif(f *testing.F) {
	base := quadrantJPEG(f, 8, 8)
	f.Add(base)
	f.Add(withExif(f, base, exifSpec{Orientation: 6, Taken: "2026:11:30 18:40:05"}))
	f.Add(withExif(f, base, exifSpec{Order: binary.BigEndian, Orientation: 8,
		Lat: [3][2]uint32{{48, 1}, {51, 1}, {238, 10}}, Lng: [3][2]uint32{{2, 1}, {21, 1}, {799, 100}},
		LatRef: "S", LngRef: "W"}))
	f.Add([]byte("\x89PNG\r\n\x1a\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		journal.ReadExif(data, time.UTC)
	})
}
