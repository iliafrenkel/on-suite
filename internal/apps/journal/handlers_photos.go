package journal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"
)

// photoCacheControl: private (signed-in only), a day, as Books' covers.
const photoCacheControl = "private, max-age=86400"

const (
	photoTooBig  = "Photos can be up to 20 MB."
	photoNotRead = "That photo couldn't be read."
)

// photoRejected answers an upload that can't be used: 422 and the reason as
// plain text, for the composer's script to show beside the picker.
func (a *App) photoRejected(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = io.WriteString(w, msg)
}

// processPhoto reads the upload and runs ProcessPhoto holding one of
// photoSem's slots, so only a couple of photos are read into memory and
// decoded at once. The upload waits on disk (or in the form's small memory
// buffer) for its slot, not as a 20 MB slice (#655).
func (a *App) processPhoto(ctx context.Context, file io.Reader) (ProcessedPhoto, error) {
	select {
	case a.photoSem <- struct{}{}:
		defer func() { <-a.photoSem }()
	case <-ctx.Done():
		return ProcessedPhoto{}, ctx.Err()
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPhotoBytes+1))
	if err != nil {
		return ProcessedPhoto{}, photoErr(photoNotRead)
	}
	if len(data) > maxPhotoBytes {
		return ProcessedPhoto{}, photoErr(photoTooBig)
	}
	return ProcessPhoto(data, time.Local)
}

// readPhotoPart finds the optional multipart part "photo" without reading
// it: the open file, or nil when the request has none (not multipart, no
// part, or an empty file picker). The caller closes it. A non-empty msg is
// the reason the part can't be used.
func readPhotoPart(r *http.Request) (file multipart.File, msg string) {
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.Is(err, http.ErrNotMultipart):
			return nil, ""
		case errors.As(err, &tooLarge):
			return nil, photoTooBig
		}
		return nil, photoNotRead
	}
	file, header, err := r.FormFile("photo")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, ""
	}
	if err != nil {
		return nil, photoNotRead
	}
	if header.Size == 0 && header.Filename == "" {
		_ = file.Close()
		return nil, ""
	}
	if header.Size > maxPhotoBytes {
		_ = file.Close()
		return nil, photoTooBig
	}
	return file, ""
}

// uploadPhoto takes one photo in field "photo", processes it, stages it and
// answers with its composer tile.
func (a *App) uploadPhoto(w http.ResponseWriter, r *http.Request) {
	uid, ok := a.userID(w, r)
	if !ok {
		return
	}
	file, msg := readPhotoPart(r)
	if file != nil {
		defer func() { _ = file.Close() }()
	} else if msg == "" {
		msg = photoNotRead
	}
	if msg != "" {
		a.photoRejected(w, msg)
		return
	}

	p, err := a.processPhoto(r.Context(), file)
	var pe *PhotoError
	switch {
	case errors.As(err, &pe):
		a.photoRejected(w, pe.Message)
		return
	case err != nil:
		if r.Context().Err() == nil {
			a.deps.Errors.Internal(w, r, err)
		}
		return
	}
	ph, err := a.store.AddPhoto(r.Context(), uid, p)
	if err != nil {
		a.deps.Errors.Internal(w, r, err)
		return
	}
	if err := a.deps.Render.Fragment(w, http.StatusOK, "journal/compose", "journal-photo-tile", newPhotoTile(ph, "")); err != nil {
		a.deps.Log.Error("journal photo tile", "error", err)
	}
}

// servePhoto and serveThumb answer a photo's full and small JPEG to its owner.
func (a *App) servePhoto(w http.ResponseWriter, r *http.Request) { a.servePhotoData(w, r, false) }
func (a *App) serveThumb(w http.ResponseWriter, r *http.Request) { a.servePhotoData(w, r, true) }

func (a *App) servePhotoData(w http.ResponseWriter, r *http.Request, thumb bool) {
	uid, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	data, sha, err := a.store.PhotoData(r.Context(), uid, id, thumb)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	etag := `"` + sha
	if thumb {
		etag += "-t"
	}
	etag += `"`
	h := w.Header()
	h.Set("Cache-Control", photoCacheControl)
	h.Set("ETag", etag)
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "image/jpeg")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// photoTile is what one composer photo tile shows. The Exif fields are the
// original's date, time and place, for the composer's Apply chip.
type photoTile struct {
	ID                                              int64
	Caption                                         string
	Width, Height                                   int
	ExifDate, ExifTime, ExifLabel, ExifLat, ExifLng string
}

func newPhotoTile(p Photo, caption string) photoTile {
	t := photoTile{ID: p.ID, Caption: caption, Width: p.Width, Height: p.Height}
	var parts []string
	if p.TakenAt != nil {
		local := p.TakenAt.In(time.Local)
		t.ExifDate, t.ExifTime = local.Format("2006-01-02"), local.Format("15:04")
		parts = append(parts, local.Format("2 Jan 15:04"))
	}
	if p.Lat != nil && p.Lng != nil {
		t.ExifLat, t.ExifLng = fmt.Sprintf("%.6f", *p.Lat), fmt.Sprintf("%.6f", *p.Lng)
		parts = append(parts, fmt.Sprintf("%.2f, %.2f", *p.Lat, *p.Lng))
	}
	for i, s := range parts {
		if i > 0 {
			t.ExifLabel += " · "
		}
		t.ExifLabel += s
	}
	return t
}
