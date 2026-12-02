package journal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"time"

	// Decoders registered for image.Decode / image.DecodeConfig.
	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxPhotoBytes  = 20 << 20   // upload cap per photo
	maxPixels      = 50_000_000 // decoded size cap, checked before decoding
	maxStoredBytes = 1 << 20    // stored JPEG cap
	maxPhotos      = 10         // photos per entry

	storedEdge   = 2048
	fallbackEdge = 1600
	thumbEdge    = 640
)

// paper is the colour transparency is flattened onto (#fbf9f5).
var paper = color.RGBA{R: 0xfb, G: 0xf9, B: 0xf5, A: 0xff}

// ProcessedPhoto is an upload turned into what the journal stores: an upright
// JPEG with no EXIF, its thumbnail, and the EXIF the original carried.
type ProcessedPhoto struct {
	JPEG, Thumb   []byte
	Width, Height int    // of JPEG, after orientation
	SHA256        string // hex digest of JPEG
	Exif          Exif   // read from the original upload
}

// PhotoError is a photo the journal refuses; Message is shown to the user.
type PhotoError struct{ Message string }

func (e *PhotoError) Error() string { return e.Message }

// Unwrap makes a PhotoError an ErrInvalid.
func (e *PhotoError) Unwrap() error { return ErrInvalid }

func photoErr(msg string) error { return &PhotoError{Message: msg} }

// ProcessPhoto validates an uploaded image and turns it into a JPEG of at most
// 2048 px on the long edge and 1 MB, plus a 640 px thumbnail (spec §5.1).
// Transparency is flattened onto paper, and the result is upright and carries
// no EXIF; the original's EXIF is returned in Exif (JPEG input only).
//
// Deviation from the spec's order: the image is scaled first and then turned
// to its EXIF orientation. Scaling onto a paper canvas flattens transparency
// in the same step, and turning the small image is far cheaper than turning a
// 48 MP one; the result is the same.
func ProcessPhoto(data []byte, loc *time.Location) (ProcessedPhoto, error) {
	if len(data) > maxPhotoBytes {
		return ProcessedPhoto{}, photoErr("Photos can be up to 20 MB.")
	}
	ctype := http.DetectContentType(data)
	switch ctype {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		return ProcessedPhoto{}, photoErr("That file isn't a JPEG, PNG, WebP or GIF image.")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ProcessedPhoto{}, photoErr("That photo couldn't be read.")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return ProcessedPhoto{}, photoErr("That photo is too large to process.")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ProcessedPhoto{}, photoErr("That photo couldn't be read.")
	}

	var ex Exif
	if ctype == "image/jpeg" {
		ex = ReadExif(data, loc)
	}

	scaled := scaleOnto(src, storedEdge)
	full := orient(scaled, ex.Orientation)

	out, ok := encodeUnder(full, []int{85, 75, 65})
	if !ok && longEdge(full) > fallbackEdge {
		full = scaleOnto(full, fallbackEdge)
		out, ok = encodeUnder(full, []int{75, 65})
	}
	if !ok {
		return ProcessedPhoto{}, photoErr("That photo couldn't be made small enough.")
	}

	thumb, err := makeThumb(full)
	if err != nil {
		return ProcessedPhoto{}, photoErr("That photo couldn't be read.")
	}

	sum := sha256.Sum256(out)
	b := full.Bounds()
	return ProcessedPhoto{
		JPEG: out, Thumb: thumb,
		Width: b.Dx(), Height: b.Dy(),
		SHA256: hex.EncodeToString(sum[:]),
		Exif:   ex,
	}, nil
}

// badArchivePhoto is the one message for any archive photo the journal
// won't take back.
const badArchivePhoto = "A photo in the archive is missing or isn't valid."

// RebuildThumb takes a photo back from an archive: it must already be what
// the journal stores (a JPEG of at most 1 MB and 2048 px on the long edge),
// and is kept byte-for-byte; only its thumbnail is made afresh. Anything
// else is a *PhotoError.
func RebuildThumb(jpegData []byte) (ProcessedPhoto, error) {
	if len(jpegData) > maxStoredBytes || http.DetectContentType(jpegData) != "image/jpeg" {
		return ProcessedPhoto{}, photoErr(badArchivePhoto)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpegData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || max(cfg.Width, cfg.Height) > storedEdge {
		return ProcessedPhoto{}, photoErr(badArchivePhoto)
	}
	img, err := jpeg.Decode(bytes.NewReader(jpegData))
	if err != nil {
		return ProcessedPhoto{}, photoErr(badArchivePhoto)
	}
	thumb, err := makeThumb(img)
	if err != nil {
		return ProcessedPhoto{}, photoErr(badArchivePhoto)
	}
	sum := sha256.Sum256(jpegData)
	return ProcessedPhoto{
		JPEG: jpegData, Thumb: thumb,
		Width: cfg.Width, Height: cfg.Height,
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

// makeThumb is img's thumbnail: at most thumbEdge on the long edge, as a
// quality-80 JPEG.
func makeThumb(img image.Image) ([]byte, error) {
	if longEdge(img) > thumbEdge {
		img = scaleOnto(img, thumbEdge)
	}
	var tb bytes.Buffer
	if err := jpeg.Encode(&tb, img, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return tb.Bytes(), nil
}

func longEdge(img image.Image) int {
	b := img.Bounds()
	return max(b.Dx(), b.Dy())
}

// scaleOnto draws src onto a paper-coloured canvas whose long edge is at most
// edge (never upscaling), using Catmull-Rom.
func scaleOnto(src image.Image, edge int) *image.RGBA {
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if long := max(w, h); long > edge {
		w = max(1, w*edge/long)
		h = max(1, h*edge/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, sb, draw.Over, nil)
	return dst
}

// encodeUnder tries each quality in turn and returns the first JPEG within
// maxStoredBytes.
func encodeUnder(img image.Image, qualities []int) ([]byte, bool) {
	for _, q := range qualities {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, false
		}
		if buf.Len() <= maxStoredBytes {
			return buf.Bytes(), true
		}
	}
	return nil, false
}

// orient turns img upright for EXIF orientation o (1-8); anything else leaves
// it as is. Orientations 5-8 swap width and height.
func orient(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			si := img.PixOffset(x, y)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], img.Pix[si:si+4])
		}
	}
	return dst
}
