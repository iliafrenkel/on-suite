package journal

import (
	"encoding/binary"
	"time"
)

// Exif is what ReadExif finds in a photo: its orientation, when it was taken
// and where. Fields that are absent or unreadable are zero or nil.
type Exif struct {
	Orientation int // 1-8, or 0 when absent or out of range
	TakenAt     *time.Time
	Lat, Lng    *float64
}

// ReadExif reads orientation, date taken and GPS position from the first APP1
// "Exif" segment of a JPEG (spec §5.1). It is hand-written because four tags
// don't justify a dependency. It never fails and never panics: every offset is
// bounds-checked, and anything out of range, with a zero denominator or
// otherwise malformed drops that field only. Cameras record local wall time,
// so DateTimeOriginal is read in loc and returned in UTC.
func ReadExif(data []byte, loc *time.Location) Exif {
	tiff := findExifTIFF(data)
	if len(tiff) < 8 {
		return Exif{}
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return Exif{}
	}
	if bo.Uint16(tiff[2:]) != 42 {
		return Exif{}
	}
	r := exifReader{tiff: tiff, bo: bo}
	var out Exif
	ifd0 := r.entries(int(bo.Uint32(tiff[4:])))

	if e, ok := ifd0[0x0112]; ok {
		if v, ok := r.short(e); ok && v >= 1 && v <= 8 {
			out.Orientation = int(v)
		}
	}
	if e, ok := ifd0[0x8769]; ok {
		if off, ok := r.long(e); ok {
			if d, ok := r.entries(off)[0x9003]; ok {
				if s, ok := r.ascii(d); ok {
					if loc == nil {
						loc = time.UTC
					}
					if t, err := time.ParseInLocation("2006:01:02 15:04:05", s, loc); err == nil {
						t = t.UTC()
						out.TakenAt = &t
					}
				}
			}
		}
	}
	if e, ok := ifd0[0x8825]; ok {
		if off, ok := r.long(e); ok {
			gps := r.entries(off)
			out.Lat = r.coordinate(gps[0x0001], gps[0x0002], "S", 90)
			out.Lng = r.coordinate(gps[0x0003], gps[0x0004], "W", 180)
		}
	}
	return out
}

// findExifTIFF walks the JPEG markers from SOI up to SOS and returns the TIFF
// block of the first APP1 segment that starts with "Exif\0\0", or nil.
func findExifTIFF(data []byte) []byte {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil
	}
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			return nil
		}
		marker := data[pos+1]
		if marker == 0xFF { // fill byte
			pos++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI: no more metadata
			return nil
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8) { // no length
			pos += 2
			continue
		}
		n := int(binary.BigEndian.Uint16(data[pos+2:]))
		if n < 2 || pos+2+n > len(data) {
			return nil
		}
		seg := data[pos+4 : pos+2+n]
		if marker == 0xE1 && len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00" {
			return seg[6:]
		}
		pos += 2 + n
	}
	return nil
}

type exifReader struct {
	tiff []byte
	bo   binary.ByteOrder
}

// exifEntry is one 12-byte IFD entry.
type exifEntry struct {
	typ   uint16
	count uint32
	field []byte // the 4-byte value/offset field
}

// entries parses the IFD at off, or returns an empty map if it doesn't fit.
func (r exifReader) entries(off int) map[uint16]exifEntry {
	out := map[uint16]exifEntry{}
	if off < 0 || off+2 > len(r.tiff) {
		return out
	}
	n := int(r.bo.Uint16(r.tiff[off:]))
	for i := 0; i < n; i++ {
		p := off + 2 + 12*i
		if p+12 > len(r.tiff) {
			break
		}
		out[r.bo.Uint16(r.tiff[p:])] = exifEntry{
			typ:   r.bo.Uint16(r.tiff[p+2:]),
			count: r.bo.Uint32(r.tiff[p+4:]),
			field: r.tiff[p+8 : p+12],
		}
	}
	return out
}

// data returns the bytes of an entry's value, whether inline or at an offset.
func (r exifReader) data(e exifEntry, size int) ([]byte, bool) {
	if size < 0 || size > len(r.tiff) {
		return nil, false
	}
	if size <= 4 {
		return e.field[:size], true
	}
	off := int(r.bo.Uint32(e.field))
	if off < 0 || off > len(r.tiff)-size {
		return nil, false
	}
	return r.tiff[off : off+size], true
}

func (r exifReader) short(e exifEntry) (uint16, bool) {
	if e.typ != 3 || e.count < 1 {
		return 0, false
	}
	return r.bo.Uint16(e.field), true
}

func (r exifReader) long(e exifEntry) (int, bool) {
	if e.typ != 4 || e.count < 1 {
		return 0, false
	}
	v := r.bo.Uint32(e.field)
	if v > uint32(len(r.tiff)) {
		return 0, false
	}
	return int(v), true
}

func (r exifReader) ascii(e exifEntry) (string, bool) {
	if e.typ != 2 || e.count < 1 || e.count > uint32(len(r.tiff)) {
		return "", false
	}
	b, ok := r.data(e, int(e.count))
	if !ok {
		return "", false
	}
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	return string(b), true
}

// coordinate turns a reference ("N"/"S"/"E"/"W") and three RATIONALs
// (degrees, minutes, seconds) into signed decimal degrees; neg is the
// reference letter that makes the result negative. A value beyond limit
// degrees (90 for latitude, 180 for longitude) is dropped.
func (r exifReader) coordinate(ref, val exifEntry, neg string, limit float64) *float64 {
	if ref.field == nil || val.field == nil {
		return nil
	}
	s, ok := r.ascii(ref)
	if !ok || (s != "N" && s != "S" && s != "E" && s != "W") {
		return nil
	}
	if val.typ != 5 || val.count != 3 {
		return nil
	}
	b, ok := r.data(val, 24)
	if !ok {
		return nil
	}
	var parts [3]float64
	for i := range parts {
		num := r.bo.Uint32(b[8*i:])
		den := r.bo.Uint32(b[8*i+4:])
		if den == 0 {
			return nil
		}
		parts[i] = float64(num) / float64(den)
	}
	v := parts[0] + parts[1]/60 + parts[2]/3600
	if s == neg {
		v = -v
	}
	if v < -limit || v > limit {
		return nil
	}
	return &v
}
