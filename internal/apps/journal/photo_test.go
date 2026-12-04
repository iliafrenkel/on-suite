package journal_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

const tinyWebP = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="

func process(t *testing.T, data []byte) journal.ProcessedPhoto {
	t.Helper()
	p, err := journal.ProcessPhoto(data, nil)
	if err != nil {
		t.Fatalf("ProcessPhoto: %v", err)
	}
	return p
}

func decodeJPEG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	return img
}

func near(c color.Color, r, g, b, tol int) bool {
	cr, cg, cb, _ := c.RGBA()
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	return abs(int(cr>>8)-r) <= tol && abs(int(cg>>8)-g) <= tol && abs(int(cb>>8)-b) <= tol
}

func TestProcessPhotoTypes(t *testing.T) {
	webp, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatal(err)
	}
	var gifBuf bytes.Buffer
	pal := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	if err := gif.Encode(&gifBuf, pal, nil); err != nil {
		t.Fatal(err)
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"jpeg": quadrantJPEG(t, 16, 16),
		"png":  pngBuf.Bytes(),
		"gif":  gifBuf.Bytes(),
		"webp": webp,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			p := process(t, data)
			if len(p.JPEG) < 2 || p.JPEG[0] != 0xFF || p.JPEG[1] != 0xD8 {
				t.Errorf("output does not start with FF D8")
			}
			if len(p.Thumb) < 2 || p.Thumb[0] != 0xFF || p.Thumb[1] != 0xD8 {
				t.Errorf("thumbnail does not start with FF D8")
			}
			if len(p.SHA256) != 64 {
				t.Errorf("SHA256 = %q", p.SHA256)
			}
		})
	}
}

func TestProcessPhotoDownscales(t *testing.T) {
	t.Parallel() // seconds of CPU under -race and shares nothing, so let it overlap
	p := process(t, noisePNG(t, 4000, 3000))
	if p.Width != 2048 || p.Height != 1536 {
		t.Errorf("size = %dx%d, want 2048x1536", p.Width, p.Height)
	}
	if len(p.JPEG) > 1<<20 {
		t.Errorf("JPEG is %d bytes", len(p.JPEG))
	}
	b := decodeJPEG(t, p.Thumb).Bounds()
	if b.Dx() != 640 || b.Dy() != 480 {
		t.Errorf("thumb = %dx%d, want 640x480", b.Dx(), b.Dy())
	}
}

func TestProcessPhotoNeverUpscales(t *testing.T) {
	p := process(t, noisePNG(t, 300, 200))
	if p.Width != 300 || p.Height != 200 {
		t.Errorf("size = %dx%d, want 300x200", p.Width, p.Height)
	}
	b := decodeJPEG(t, p.Thumb).Bounds()
	if b.Dx() != 300 || b.Dy() != 200 {
		t.Errorf("thumb = %dx%d, want 300x200", b.Dx(), b.Dy())
	}
}

func TestProcessPhotoOrientation(t *testing.T) {
	const (
		red = iota
		green
		white
		blue
	)
	want := map[int]int{1: red, 2: green, 3: white, 4: blue, 5: red, 6: blue, 7: white, 8: green}
	cols := [4][3]int{{255, 0, 0}, {0, 255, 0}, {255, 255, 255}, {0, 0, 255}}
	for o := 1; o <= 8; o++ {
		data := withExif(t, quadrantJPEG(t, 64, 32), exifSpec{Orientation: o})
		p := process(t, data)
		w, h := 64, 32
		if o >= 5 {
			w, h = 32, 64
		}
		if p.Width != w || p.Height != h {
			t.Errorf("orientation %d: size %dx%d, want %dx%d", o, p.Width, p.Height, w, h)
		}
		img := decodeJPEG(t, p.JPEG)
		if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
			t.Errorf("orientation %d: decoded %dx%d, want %dx%d", o, b.Dx(), b.Dy(), w, h)
			continue
		}
		c := cols[want[o]]
		if !near(img.At(2, 2), c[0], c[1], c[2], 40) {
			t.Errorf("orientation %d: top-left pixel %v, want %v", o, img.At(2, 2), c)
		}
	}
}

func TestProcessPhotoDropsExif(t *testing.T) {
	data := withExif(t, quadrantJPEG(t, 32, 32), exifSpec{
		Lat: [3][2]uint32{{48, 1}, {51, 1}, {0, 1}}, LatRef: "N",
		Lng: [3][2]uint32{{2, 1}, {21, 1}, {0, 1}}, LngRef: "E",
	})
	p := process(t, data)
	if bytes.Contains(p.JPEG, []byte("Exif\x00\x00")) {
		t.Error("stored JPEG still carries EXIF")
	}
	if p.Exif.Lat == nil {
		t.Error("Exif.Lat is nil, want the original position")
	}
}

func TestProcessPhotoFlattens(t *testing.T) {
	p := process(t, transparentPNG(t, 100, 100))
	img := decodeJPEG(t, p.JPEG)
	if !near(img.At(50, 50), 0xfb, 0xf9, 0xf5, 6) {
		t.Errorf("centre pixel = %v, want #fbf9f5", img.At(50, 50))
	}
}

func TestProcessPhotoStaysUnderCap(t *testing.T) {
	t.Parallel() // seconds of CPU under -race and shares nothing, so let it overlap
	var buf bytes.Buffer
	if err := png.Encode(&buf, noiseRGBA(2048, 2048)); err != nil {
		t.Fatal(err)
	}
	p, err := journal.ProcessPhoto(buf.Bytes(), nil)
	if err != nil {
		var pe *journal.PhotoError
		if !errors.As(err, &pe) || pe.Message != "That photo couldn't be made small enough." {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if len(p.JPEG) > 1<<20 {
		t.Errorf("JPEG is %d bytes, over the cap", len(p.JPEG))
	}
}

// A photo still over 1 MB at 2048 px and the lowest quality is retried at
// 1600 px (#657). The top 60% is noise and the rest flat: too busy for 2048
// px at q65, small enough at 1600 (40-80% noise all land here).
func TestProcessPhotoFallsBackTo1600(t *testing.T) {
	t.Parallel() // seconds of CPU under -race and shares nothing, so let it overlap
	img := noiseRGBA(2048, 2048)
	flat := 2048 * 60 / 100
	for y := flat; y < 2048; y++ {
		for x := 0; x < 2048; x++ {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 200, 190, 180
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p, err := journal.ProcessPhoto(buf.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 1600 || p.Height != 1600 {
		t.Errorf("size = %dx%d, want the 1600 px fallback", p.Width, p.Height)
	}
	if len(p.JPEG) > 1<<20 {
		t.Errorf("JPEG is %d bytes, over the cap", len(p.JPEG))
	}
}

func TestProcessPhotoRejects(t *testing.T) {
	jpg := quadrantJPEG(t, 64, 64)
	cases := []struct {
		name string
		data []byte
		msg  string
	}{
		{"text", []byte("hello"), "That file isn't a JPEG, PNG, WebP or GIF image."},
		{"truncated", jpg[:len(jpg)/2], "That photo couldn't be read."},
		{"huge", hugePNGHeader(t, 30000, 30000), "That photo is too large to process."},
		{"too big", make([]byte, 20<<20+1), "Photos can be up to 20 MB."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := journal.ProcessPhoto(c.data, nil)
			var pe *journal.PhotoError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *PhotoError", err)
			}
			if pe.Message != c.msg {
				t.Errorf("message = %q, want %q", pe.Message, c.msg)
			}
			if !errors.Is(err, journal.ErrInvalid) {
				t.Error("error does not wrap ErrInvalid")
			}
		})
	}
}

func TestRebuildThumb(t *testing.T) {
	t.Parallel() // seconds of CPU under -race and shares nothing, so let it overlap
	stored := process(t, quadrantJPEG(t, 2048, 1536))
	got, err := journal.RebuildThumb(stored.JPEG)
	if err != nil {
		t.Fatalf("RebuildThumb: %v", err)
	}
	if !bytes.Equal(got.JPEG, stored.JPEG) {
		t.Error("JPEG changed; want it kept byte-for-byte")
	}
	if got.Width != 2048 || got.Height != 1536 || got.SHA256 != stored.SHA256 {
		t.Errorf("size/sha = %dx%d %s, want 2048x1536 %s", got.Width, got.Height, got.SHA256, stored.SHA256)
	}
	if b := decodeJPEG(t, got.Thumb).Bounds(); b.Dx() != 640 || b.Dy() != 480 {
		t.Errorf("thumb = %dx%d, want 640x480", b.Dx(), b.Dy())
	}

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	const msg = "A photo in the archive is missing or isn't valid."
	for name, data := range map[string][]byte{
		"png":       pngBuf.Bytes(),
		"3 MB jpeg": append(quadrantJPEG(t, 8, 8), make([]byte, 3<<20)...),
		"3000 px":   quadrantJPEG(t, 3000, 8),
		"truncated": stored.JPEG[:len(stored.JPEG)/2],
	} {
		_, err := journal.RebuildThumb(data)
		var pe *journal.PhotoError
		if !errors.As(err, &pe) || pe.Message != msg {
			t.Errorf("%s: err = %v, want PhotoError %q", name, err, msg)
		}
	}
}
