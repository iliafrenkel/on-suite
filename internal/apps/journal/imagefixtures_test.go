package journal_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"
)

// quadrantJPEG returns a w x h JPEG: top-left red, top-right green,
// bottom-left blue, bottom-right white.
func quadrantJPEG(t testing.TB, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch {
			case y < h/2 && x < w/2:
				c = color.RGBA{R: 255, A: 255}
			case y < h/2:
				c = color.RGBA{G: 255, A: 255}
			case x < w/2:
				c = color.RGBA{B: 255, A: 255}
			default:
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// exifSpec describes the EXIF tags withExif writes; zero values omit a tag.
type exifSpec struct {
	Order       binary.ByteOrder // defaults to little-endian
	Orientation int
	Taken       string
	Lat, Lng    [3][2]uint32
	LatRef      string
	LngRef      string
}

type ifdEntry struct {
	tag   uint16
	typ   uint16
	count uint32
	val   []byte // inline value (<=4 bytes) or data placed after the IFD
	// sub, when set, is the offset-to-be of a sub-IFD (filled in by build).
	sub int
}

// withExif inserts an APP1 Exif segment right after the SOI of jpeg.
func withExif(t testing.TB, jpegData []byte, e exifSpec) []byte {
	t.Helper()
	bo := e.Order
	if bo == nil {
		bo = binary.LittleEndian
	}
	var tiff bytes.Buffer
	if bo == binary.LittleEndian {
		tiff.WriteString("II")
	} else {
		tiff.WriteString("MM")
	}
	u16 := func(v uint16) []byte { b := make([]byte, 2); bo.PutUint16(b, v); return b }
	u32 := func(v uint32) []byte { b := make([]byte, 4); bo.PutUint32(b, v); return b }
	tiff.Write(u16(42))
	tiff.Write(u32(8))

	// writeIFD appends an IFD at the current end of tiff (which must be at
	// the offset the caller promised). Out-of-line data follows the IFD.
	writeIFD := func(entries []ifdEntry) {
		start := tiff.Len()
		dataOff := start + 2 + 12*len(entries) + 4
		var data bytes.Buffer
		tiff.Write(u16(uint16(len(entries))))
		for _, en := range entries {
			tiff.Write(u16(en.tag))
			tiff.Write(u16(en.typ))
			tiff.Write(u32(en.count))
			switch {
			case en.sub != 0:
				tiff.Write(u32(uint32(en.sub)))
			case len(en.val) <= 4:
				v := append([]byte{}, en.val...)
				for len(v) < 4 {
					v = append(v, 0)
				}
				tiff.Write(v)
			default:
				tiff.Write(u32(uint32(dataOff + data.Len())))
				data.Write(en.val)
			}
		}
		tiff.Write(u32(0))
		tiff.Write(data.Bytes())
	}
	rationals := func(r [3][2]uint32) []byte {
		var b []byte
		for _, p := range r {
			b = append(b, u32(p[0])...)
			b = append(b, u32(p[1])...)
		}
		return b
	}
	asciiVal := func(s string) []byte { return append([]byte(s), 0) }

	hasGPS := e.LatRef != "" || e.LngRef != "" || e.Lat != [3][2]uint32{} || e.Lng != [3][2]uint32{}
	var ifd0, exifIFD, gpsIFD []ifdEntry
	if e.Orientation != 0 {
		ifd0 = append(ifd0, ifdEntry{tag: 0x0112, typ: 3, count: 1, val: u16(uint16(e.Orientation))})
	}
	if e.Taken != "" {
		exifIFD = append(exifIFD, ifdEntry{tag: 0x9003, typ: 2, count: uint32(len(e.Taken) + 1), val: asciiVal(e.Taken)})
		ifd0 = append(ifd0, ifdEntry{tag: 0x8769, typ: 4, count: 1})
	}
	if hasGPS {
		if e.LatRef != "" {
			gpsIFD = append(gpsIFD, ifdEntry{tag: 1, typ: 2, count: 2, val: asciiVal(e.LatRef)})
		}
		if e.Lat != [3][2]uint32{} {
			gpsIFD = append(gpsIFD, ifdEntry{tag: 2, typ: 5, count: 3, val: rationals(e.Lat)})
		}
		if e.LngRef != "" {
			gpsIFD = append(gpsIFD, ifdEntry{tag: 3, typ: 2, count: 2, val: asciiVal(e.LngRef)})
		}
		if e.Lng != [3][2]uint32{} {
			gpsIFD = append(gpsIFD, ifdEntry{tag: 4, typ: 5, count: 3, val: rationals(e.Lng)})
		}
		ifd0 = append(ifd0, ifdEntry{tag: 0x8825, typ: 4, count: 1})
	}

	// Sizes of each IFD including out-of-line data, to compute offsets.
	size := func(entries []ifdEntry) int {
		n := 2 + 12*len(entries) + 4
		for _, en := range entries {
			if en.sub == 0 && len(en.val) > 4 {
				n += len(en.val)
			}
		}
		return n
	}
	next := 8 + size(ifd0)
	for i := range ifd0 {
		switch ifd0[i].tag {
		case 0x8769:
			ifd0[i].sub = next
		case 0x8825:
			// GPS follows the Exif IFD if there is one.
		}
	}
	if len(exifIFD) > 0 {
		next += size(exifIFD)
	}
	for i := range ifd0 {
		if ifd0[i].tag == 0x8825 {
			ifd0[i].sub = next
		}
	}
	if len(ifd0) == 0 {
		// Nothing to write: an empty IFD0.
		writeIFD(nil)
	} else {
		writeIFD(ifd0)
	}
	if len(exifIFD) > 0 {
		writeIFD(exifIFD)
	}
	if hasGPS {
		writeIFD(gpsIFD)
	}

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1}
	seg = append(seg, byte((len(payload)+2)>>8), byte(len(payload)+2))
	seg = append(seg, payload...)

	out := append([]byte{}, jpegData[:2]...)
	out = append(out, seg...)
	return append(out, jpegData[2:]...)
}

// noisePNG returns a w x h opaque PNG of random colour blocks.
func noisePNG(t testing.TB, w, h int) []byte {
	t.Helper()
	// Random 16x16 blocks: still noisy for JPEG, but PNG shrinks it enough to
	// keep a 4000x3000 fixture under the 20 MB upload cap.
	rng := rand.New(rand.NewSource(1))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for by := 0; by < h; by += 16 {
		for bx := 0; bx < w; bx += 16 {
			c := color.RGBA{R: uint8(rng.Intn(256)), G: uint8(rng.Intn(256)), B: uint8(rng.Intn(256)), A: 255}
			for y := by; y < min(by+16, h); y++ {
				for x := bx; x < min(bx+16, w); x++ {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// noiseRGBA returns a w x h opaque image of random pixels (fixed seed).
func noiseRGBA(w, h int) *image.RGBA {
	rng := rand.New(rand.NewSource(1))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng.Read(img.Pix)
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}

// transparentPNG returns a fully transparent w x h PNG.
func transparentPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// hugePNGHeader returns a PNG signature plus an IHDR claiming w x h pixels
// (with a correct CRC) and nothing else.
func hugePNGHeader(t testing.TB, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 0, 17)
	ihdr = append(ihdr, "IHDR"...)
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(w))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(h))
	ihdr = append(ihdr, 8, 2, 0, 0, 0) // 8-bit RGB, no interlace
	binary.Write(&buf, binary.BigEndian, uint32(13))
	buf.Write(ihdr)
	binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(ihdr))
	return buf.Bytes()
}
