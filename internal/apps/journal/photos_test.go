package journal_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

// processed is a small photo run through ProcessPhoto, ready to store.
func processed(t *testing.T) journal.ProcessedPhoto {
	t.Helper()
	p, err := journal.ProcessPhoto(quadrantJPEG(t, 64, 48), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// stage stores a staged photo for user and returns its id.
func stage(t *testing.T, st *journal.Store, user int64) int64 {
	t.Helper()
	ph, err := st.AddPhoto(context.Background(), user, processed(t))
	if err != nil {
		t.Fatal(err)
	}
	return ph.ID
}

// createWithPhotos saves an entry for user listing photos in order.
func createWithPhotos(t *testing.T, st *journal.Store, user int64, photos ...journal.PhotoInput) journal.Entry {
	t.Helper()
	e, err := st.Create(context.Background(), user, journal.EntryFields{Body: "with photos", At: at(2026, 12, 1, 3), Words: 2, Photos: photos})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func photoIDs(ps []journal.Photo) []int64 {
	ids := make([]int64, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	return ids
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestAddPhotoStages(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	p := processed(t)
	ph, err := st.AddPhoto(ctx, alice, p)
	if err != nil {
		t.Fatal(err)
	}
	if ph.ID == 0 || ph.EntryID != 0 || ph.Width != p.Width || ph.Height != p.Height || ph.SHA256 != p.SHA256 {
		t.Errorf("AddPhoto = %+v", ph)
	}
	data, sha, err := st.PhotoData(ctx, alice, ph.ID, false)
	if err != nil || !bytes.Equal(data, p.JPEG) || sha != p.SHA256 {
		t.Errorf("PhotoData = %d bytes, %q, %v", len(data), sha, err)
	}
	thumb, _, err := st.PhotoData(ctx, alice, ph.ID, true)
	if err != nil || !bytes.Equal(thumb, p.Thumb) {
		t.Errorf("PhotoData thumb = %d bytes, %v", len(thumb), err)
	}
	if _, _, err := st.PhotoData(ctx, bob, ph.ID, false); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("bob PhotoData = %v, want ErrNotFound", err)
	}
	if _, _, err := st.PhotoData(ctx, alice, ph.ID+100, false); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("missing PhotoData = %v, want ErrNotFound", err)
	}
}

func TestAddPhotoKeepsExif(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 3))
	p := processed(t)
	taken := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	lat, lng := 0.0, -0.5
	p.Exif = journal.Exif{TakenAt: &taken, Lat: &lat, Lng: &lng}
	ph, err := st.AddPhoto(context.Background(), alice, p)
	if err != nil {
		t.Fatal(err)
	}
	e := createWithPhotos(t, st, alice, journal.PhotoInput{ID: ph.ID})
	got := e.Photos[0]
	if got.TakenAt == nil || !got.TakenAt.Equal(taken) || got.Lat == nil || *got.Lat != 0 || got.Lng == nil || *got.Lng != -0.5 {
		t.Errorf("photo = %+v", got)
	}
}

func TestSavePhotosWithEntry(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 3))
	a, b := stage(t, st, alice), stage(t, st, alice)
	e := createWithPhotos(t, st, alice, journal.PhotoInput{ID: b, Caption: "second"}, journal.PhotoInput{ID: a, Caption: "first"})
	if got := photoIDs(e.Photos); !equalIDs(got, []int64{b, a}) {
		t.Fatalf("photos = %v, want [%d %d]", got, b, a)
	}
	for i, want := range []string{"second", "first"} {
		p := e.Photos[i]
		if p.Caption != want || p.Position != i || p.EntryID != e.ID {
			t.Errorf("photo %d = %+v", i, p)
		}
	}
	reread, err := st.Entry(context.Background(), alice, e.ID)
	if err != nil || !equalIDs(photoIDs(reread.Photos), []int64{b, a}) {
		t.Errorf("Entry photos = %v, %v", photoIDs(reread.Photos), err)
	}
}

func TestUpdateReordersAndRemoves(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	a, b := stage(t, st, alice), stage(t, st, alice)
	e := createWithPhotos(t, st, alice, journal.PhotoInput{ID: a}, journal.PhotoInput{ID: b})
	c := stage(t, st, alice)

	got, err := st.Update(ctx, alice, e.ID, journal.EntryFields{Body: "edited", At: at(2026, 12, 1, 3), Words: 1,
		Photos: []journal.PhotoInput{{ID: c}, {ID: a, Caption: "kept"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !equalIDs(photoIDs(got.Photos), []int64{c, a}) {
		t.Fatalf("photos = %v, want [%d %d]", photoIDs(got.Photos), c, a)
	}
	if got.Photos[1].Caption != "kept" || got.Photos[1].Position != 1 {
		t.Errorf("a = %+v", got.Photos[1])
	}
	if _, _, err := st.PhotoData(ctx, alice, b, false); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("removed photo PhotoData = %v, want ErrNotFound", err)
	}

	got, err = st.Update(ctx, alice, e.ID, journal.EntryFields{Body: "no photos", At: at(2026, 12, 1, 3), Words: 2})
	if err != nil || len(got.Photos) != 0 {
		t.Errorf("Update with no photos = %v, %v", photoIDs(got.Photos), err)
	}
}

func TestSetPhotosIgnoresOthers(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	foreign := stage(t, st, bob)
	elsewhere := stage(t, st, alice)
	other := createWithPhotos(t, st, alice, journal.PhotoInput{ID: elsewhere, Caption: "stays"})
	mine := stage(t, st, alice)

	e := createWithPhotos(t, st, alice,
		journal.PhotoInput{ID: foreign, Caption: "stolen"},
		journal.PhotoInput{ID: elsewhere, Caption: "moved"},
		journal.PhotoInput{ID: mine},
		journal.PhotoInput{ID: 999999})
	if got := photoIDs(e.Photos); !equalIDs(got, []int64{mine}) {
		t.Errorf("photos = %v, want only [%d]", got, mine)
	}

	o, err := st.Entry(ctx, alice, other.ID)
	if err != nil || !equalIDs(photoIDs(o.Photos), []int64{elsewhere}) || o.Photos[0].Caption != "stays" {
		t.Errorf("other entry photos = %+v, %v", o.Photos, err)
	}
	staged, err := st.Attachable(ctx, bob, 0, []int64{foreign})
	if err != nil || len(staged) != 1 || staged[0].EntryID != 0 || staged[0].Caption != "" {
		t.Errorf("bob's photo = %+v, %v; want still staged, uncaptioned", staged, err)
	}
}

func TestAttachable(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	onIt := stage(t, st, alice)
	e := createWithPhotos(t, st, alice, journal.PhotoInput{ID: onIt})
	onOther := stage(t, st, alice)
	createWithPhotos(t, st, alice, journal.PhotoInput{ID: onOther})
	staged := stage(t, st, alice)
	foreign := stage(t, st, bob)

	got, err := st.Attachable(ctx, alice, e.ID, []int64{staged, foreign, 999999, onOther, onIt})
	if err != nil {
		t.Fatal(err)
	}
	if !equalIDs(photoIDs(got), []int64{staged, onIt}) {
		t.Errorf("Attachable = %v, want [%d %d]", photoIDs(got), staged, onIt)
	}
	got, err = st.Attachable(ctx, alice, 0, []int64{onIt, staged})
	if err != nil || !equalIDs(photoIDs(got), []int64{staged}) {
		t.Errorf("Attachable for a new entry = %v, %v", photoIDs(got), err)
	}
}

func TestPhotosCascade(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	gone := createWithPhotos(t, st, alice, journal.PhotoInput{ID: stage(t, st, alice)}, journal.PhotoInput{ID: stage(t, st, alice)})
	purged := createWithPhotos(t, st, alice, journal.PhotoInput{ID: stage(t, st, alice)})
	kept := createWithPhotos(t, st, alice, journal.PhotoInput{ID: stage(t, st, alice)})
	for _, id := range []int64{gone.ID, purged.ID} {
		if err := st.Trash(ctx, alice, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.DeleteForever(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	pin(st, at(2026, 12, 22, 3))
	if n, err := st.PurgeTrash(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeTrash = %d, %v", n, err)
	}
	count := func(entryID int64) int {
		var n int
		if err := handle.QueryRow(`SELECT count(*) FROM journal_photos WHERE entry_id = ?`, entryID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(gone.ID); n != 0 {
		t.Errorf("deleted-forever entry has %d photos left", n)
	}
	if n := count(purged.ID); n != 0 {
		t.Errorf("purged entry has %d photos left", n)
	}
	if n := count(kept.ID); n != 1 {
		t.Errorf("live entry has %d photos, want 1", n)
	}
}

func TestPurgeStagedPhotos(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	now := at(2026, 12, 10, 12)

	pin(st, now.Add(-30*24*time.Hour))
	attached := stage(t, st, alice)
	createWithPhotos(t, st, alice, journal.PhotoInput{ID: attached})
	pin(st, now.Add(-25*time.Hour))
	old := stage(t, st, alice)
	pin(st, now.Add(-23*time.Hour))
	fresh := stage(t, st, alice)

	pin(st, now)
	n, err := st.PurgeStagedPhotos(ctx)
	if err != nil || n != 1 {
		t.Fatalf("PurgeStagedPhotos = %d, %v; want 1", n, err)
	}
	if _, _, err := st.PhotoData(ctx, alice, old, false); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("25 h staged photo: %v, want ErrNotFound", err)
	}
	for name, id := range map[string]int64{"23 h staged": fresh, "attached": attached} {
		if _, _, err := st.PhotoData(ctx, alice, id, false); err != nil {
			t.Errorf("%s photo: %v", name, err)
		}
	}
}

func TestListLeadPhoto(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	a, b := stage(t, st, alice), stage(t, st, alice)
	withPhotos := createWithPhotos(t, st, alice, journal.PhotoInput{ID: b}, journal.PhotoInput{ID: a})
	plain := mustCreate(t, st, alice, "no photos")

	entries, _, err := st.List(ctx, alice, journal.ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]journal.Entry{}
	for _, e := range entries {
		got[e.ID] = e
	}
	if e := got[withPhotos.ID]; e.LeadPhoto != b || e.PhotoCount != 2 {
		t.Errorf("with photos: LeadPhoto = %d, PhotoCount = %d; want %d, 2", e.LeadPhoto, e.PhotoCount, b)
	}
	if e := got[plain.ID]; e.LeadPhoto != 0 || e.PhotoCount != 0 {
		t.Errorf("plain: LeadPhoto = %d, PhotoCount = %d", e.LeadPhoto, e.PhotoCount)
	}
	found, _, err := st.List(ctx, alice, journal.ListFilter{Q: "photos"})
	if err != nil || len(found) != 2 {
		t.Fatalf("search = %d, %v", len(found), err)
	}
}

func TestOpsAddPhotoToEntry(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	e := createWithPhotos(t, st, alice, journal.PhotoInput{ID: stage(t, st, alice)})
	var added journal.Photo
	err := st.Do(ctx, func(o *journal.Ops) (err error) { added, err = o.AddPhoto(ctx, alice, e.ID, processed(t)); return })
	if err != nil || added.EntryID != e.ID || added.Position != 1 {
		t.Fatalf("AddPhoto to entry = %+v, %v", added, err)
	}
	got, err := st.Entry(ctx, alice, e.ID)
	if err != nil || len(got.Photos) != 2 || got.Photos[1].ID != added.ID {
		t.Errorf("entry photos = %v, %v", photoIDs(got.Photos), err)
	}
	err = st.Do(ctx, func(o *journal.Ops) error { _, err := o.AddPhoto(ctx, bob, e.ID, processed(t)); return err })
	if !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("bob AddPhoto to alice's entry = %v, want ErrNotFound", err)
	}
}
