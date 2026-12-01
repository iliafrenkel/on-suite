# ON Journal J2 — Photos & place Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let an entry carry up to ten photos (downscaled on upload, originals never kept) and a place (a name and, optionally, coordinates from the browser or a photo), and show them in the reading view, the timeline and quick capture.

**Architecture:** Two pure units, `exif.go` (a zero-dependency JPEG EXIF reader) and `photo.go` (decode → scale → orient → JPEG ≤ 1 MB + thumbnail; the only importer of `golang.org/x/image`), then a `journal_photos` table and store methods, photo routes (upload, serve), and template/JS work in the composer, reading view, timeline and quick capture. A photo uploads the moment it is picked and waits, *staged* (`entry_id IS NULL`), until the composer is saved; the composer's form then says which photos the entry has, in which order, with which captions.

**Tech Stack:** Go 1.22+ `ServeMux`, `html/template`, htmx 2.0.10, SQLite via `modernc.org/sqlite`, stdlib `image/jpeg|png|gif`, new `golang.org/x/image` (`draw`, `webp`), plain ES5-style JavaScript.

**Spec:** [docs/superpowers/specs/2026-12-01-on-journal-design.md](../specs/2026-12-01-on-journal-design.md) — J2 row of §2, §3.3 (quick-capture photo button, long cards' lead photo, reading view photos), §4.1 (Details: Place, Photos; Add photo button), §5.1, §5.2, §6 (`0002_photos.sql`), §8, §9. Mockups: [2026-12-01-on-journal-mockups.html](../specs/2026-12-01-on-journal-mockups.html) §1 (lead thumbnail), §2 (hero, grid), §3 (Details open: Place, Photos, EXIF chip). Builds on J1 ([plan](2026-12-01-on-journal-j1-write-and-read.md), merged as #647).

## Global Constraints

- Everything in J1's Global Constraints still holds (ids, `user_id` filtering, 404 for missing/trashed/foreign, `formatTime`/`parseTime`, `STRICT`, CSP: no inline script, no `style=""`, no `hx-on`).
- Accepted input: `image/jpeg`, `image/png`, `image/webp`, `image/gif`, by `http.DetectContentType`. Upload cap **20 MB per photo** (`maxPhotoBytes = 20 << 20`); at most **10 photos per entry** (`maxPhotos = 10`); decoded size at most **50 megapixels** (`maxPixels = 50_000_000`, checked with `image.DecodeConfig` before decoding).
- Stored image: JPEG, long edge ≤ **2048 px**, never upscaled, ≤ **1 MB** (`maxStoredBytes = 1 << 20`); qualities tried 85, 75, 65 at 2048, then 75, 65 at 1600. Thumbnail: long edge ≤ **640 px**, quality 80. Transparency flattened onto `#fbf9f5`. Stored bytes carry **no EXIF**. Scaling with `draw.CatmullRom`.
- Captions ≤ **200 runes**. Place name ≤ **120 runes**. Latitude `-90..90`, longitude `-180..180`, both or neither; `0` is a real coordinate (pointers, never a zero sentinel).
- Photo serving: owner only (staged, live and trashed entries' photos alike), else 404; `Content-Type: image/jpeg`, `ETag` = `"<sha256 hex>"` (thumbnail: `"<sha256 hex>-t"`), `Cache-Control: private, max-age=86400`, `X-Content-Type-Options: nosniff`, `If-None-Match` → `304`.
- Staged photos (uploaded, never saved with an entry) are deleted after **24 hours** (`stagedKeep = 24 * time.Hour`) by a second daily job `purge unsaved journal photos`, description `Deletes photos added in the journal composer but never saved with an entry, a day after they were added.`
- Copy, verbatim: `Add photo`, `Caption`, `Move earlier`, `Move later`, `Remove photo`, `Photo has date & place — Apply` / `Photo has a date — Apply` / `Photo has a place — Apply`, `Use current location`, `Clear coordinates`, `Finding your location…`, `Location permission was denied.`, `Couldn't find your location.`, `Place`, `Photos`. Errors: `Photos can be up to 20 MB.`, `That file isn't a JPEG, PNG, WebP or GIF image.`, `That photo couldn't be read.`, `That photo is too large to process.`, `That photo couldn't be made small enough.`, `An entry can have up to 10 photos.`, `Keep captions to 200 characters or fewer.`, `Keep the place to 120 characters or fewer.`, `Those coordinates don't look right.`
- New toolbar icons `image`, `pin` (paths from the mockups' `#t-image`/`#t-pin`) and `arrow-right` (mirror of `arrow-left`); same 24-unit grid and 1.5 stroke. Icon-only buttons have `aria-label` and `title`.
- Work on branch `feat/journal-j2` in a worktree under `.claude/worktrees/`, never on `main`. One PR as `iliafrenkel-claude`; never merge. Full check green on every commit:
  ```bash
  gofmt -l .
  go vet ./...
  go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  go mod tidy && git diff --exit-code go.mod go.sum
  go test ./... -race -count=1
  ```
- Lessons: add a helper in the task that first calls it (staticcheck U1000); `htmlassert` supports one qualifier per selector; keep `<dialog>`s out of `.stack`; `--swatch-line` exists only inside a `.swatch-c-*` container; a script-set `.value` fires no `input` event — dispatch one so drafts and summaries notice; CSS that sets `display` on an element JS hides with `hidden` needs its own `[hidden]` rule.

## Decisions (Ilia, while planning)

- **Photos upload right away.** Picking a photo uploads it, shows its thumbnail, and holds it for the form; captions, order and the EXIF chip all work before saving. Unsaved uploads are cleaned up after a day.
- **Quick capture takes one optional photo**, sent with the note.
- **An entry with a photo is never "short"**: it shows on the timeline as a card with its title (if any), excerpt, lead thumbnail and `Read entry →`.

## Deviations from the spec (decided while planning)

- **`journal_photos.entry_id` is nullable**: `NULL` is a staged upload waiting for its Save. That is what "upload right away" needs; the second purge job clears the leftovers.
- **Routes are verb-first, like J1's:** `POST /photos` (upload one), `GET /photo/{id}`, `GET /thumb/{id}` instead of `/journal/photos/{id}[/thumb]`.
- **Photo management is form state, applied on Save.** The composer's hidden `photo` inputs, in DOM order, are the entry's photos; `caption-<id>` fields hold captions. Save attaches, orders, captions, and deletes the entry's photos no longer listed, in the same transaction as the entry. Cancel therefore undoes a removal or a reorder. No separate caption, reorder or delete routes.
- **Adding, moving and removing photos needs JavaScript.** Without it, existing photos render and survive Save, and those controls are hidden. Viewing (hero, grid, full image) works without JS.
- **Scale, then orient.** Scaling onto a paper-coloured canvas flattens transparency in the same step, and turning the small image is far cheaper than turning a 48 MP one. The result is the same as the spec's order.
- **Photo processing is limited to two at a time** (`photoSem`, capacity 2), as Books limits its thumbnail fetches.
- **Drafts don't carry photos.** A reload restores the text, place and coordinates but not photos picked since the last save.
- **The lightbox has no previous/next**; it shows one photo and closes.
- **EXIF chip copy follows the mockup** (`Photo has date & place — Apply`), with the two single-item variants above.

## Review Focus

- **Hostile or awkward images:** a 25 MB file, a text file named `.jpg`, a truncated JPEG, a PNG whose header claims 30 000 × 30 000. Each gets `422` and its message, never a 500 or an out-of-memory crash. Tests in Task 2 (`ProcessPhoto`) and Task 5 (upload route).
- **Sideways phone photos:** EXIF orientations 1–8 come out upright, and the stored JPEG has no EXIF left in it. Tests in Tasks 1 and 2.
- **Someone else's photo ids:** `/photo/{id}` and `/thumb/{id}` 404; a composer Save listing another user's photo, or a photo already on a different entry, does not attach it. Tests in Tasks 4, 5 and 6.
- **Photo lifecycle:** remove-then-Cancel keeps the photo, Save removes it; Delete forever and the trash purge take photos with them; the staged purge leaves attached photos alone; a Save listing a photo the purge already took still saves the entry. Tests in Tasks 4, 5 and 6.
- **Coordinates at the edges:** latitude only, `abc`, `91`, `-181`, `NaN`, `48,85` are refused with `Those coordinates don't look right.`; `0, 0` is kept. Tests in Task 3.

## File map

| File | Responsibility |
|---|---|
| `internal/apps/journal/exif.go` | `Exif`, `ReadExif` (orientation, `DateTimeOriginal`, GPS) |
| `internal/apps/journal/photo.go` | `ProcessedPhoto`, `PhotoError`, `ProcessPhoto`; the only `golang.org/x/image` importer |
| `internal/apps/journal/photos.go` | `Photo`, `PhotoInput`, store photo methods, staged purge |
| `internal/apps/journal/handlers_photos.go` | upload, serve photo/thumbnail, tile view model |
| `internal/apps/journal/migrations/0002_photos.sql` | `journal_photos` |
| `internal/apps/journal/{entry,store,compose,view,handlers,handlers_trash,trash,admin}.go` | place, photos on entries, quick-capture photo, second job, stats |
| `internal/apps/journal/templates/{compose,entry,journal.partial}.html` | Details Place/Photos, tiles, hero/grid/lightbox, lead thumbnail, quick photo |
| `internal/apps/journal/static/journal.js` | `photos`, `exifChip`, `place`, `lightbox`, `quickPhoto`; drafts and summary extended |
| `internal/ui/toolbar_icons.go`, `internal/ui/static/app.css` | `image`, `pin`, `arrow-right`; J2 styles |
| `internal/arch/arch_test.go`, `go.mod`, `go.sum`, `AGENTS.md` | `TestXImageIsContained`, the dependency |
| `docs/user/journal.md`, `docs/screenshots/seed/journal.go` | guide, demo photos |

---

### Task 0: Worktree and branch

- [ ] **Step 1: Create the worktree**

```bash
cd /Users/iliaf/src/WEB/on-suite
git fetch origin
git worktree add .claude/worktrees/journal-j2 -b feat/journal-j2 origin/main
cd .claude/worktrees/journal-j2
go build ./cmd/onsuite
```
Expected: builds with no output. Every later command runs in this worktree.

---

### Task 1: EXIF reader

**Files:**
- Create: `internal/apps/journal/exif.go`, `internal/apps/journal/exif_test.go`, `internal/apps/journal/imagefixtures_test.go`

**Interfaces:**
- Produces:
  - `type Exif struct { Orientation int; TakenAt *time.Time; Lat, Lng *float64 }` — `Orientation` 1–8, 0 when absent or out of range; `TakenAt` in UTC.
  - `func ReadExif(data []byte, loc *time.Location) Exif` — never errors, never panics. Reads the first APP1 `Exif\0\0` segment of a JPEG; both `II` and `MM` byte orders; IFD0 `0x0112` Orientation, `0x8769` → Exif IFD `0x9003` DateTimeOriginal (`2006:01:02 15:04:05`, read in `loc`: cameras record local wall time), `0x8825` → GPS IFD `0x0001`/`0x0002` latitude ref/value, `0x0003`/`0x0004` longitude ref/value (three RATIONALs, degrees/minutes/seconds; `S`/`W` negate). Anything out of bounds, a zero denominator or a malformed value drops that field only.
  - Test helpers (in `imagefixtures_test.go`, package `journal_test`, used again by Tasks 2, 5 and 10): `quadrantJPEG(t, w, h int) []byte` (top-left red, top-right green, bottom-left blue, bottom-right white), `withExif(t, jpeg []byte, e exifSpec) []byte` inserting an APP1 right after SOI, and `exifSpec{Order binary.ByteOrder; Orientation int; Taken string; Lat, Lng [3][2]uint32; LatRef, LngRef string}` (zero values omit a tag).

- [ ] **Step 1: Write the failing tests** in `exif_test.go`:
  - `TestReadExifOrientation`: orientations 1–8, in both byte orders, read back exactly; 9 reads as 0.
  - `TestReadExifTakenAt`: `"2026:11:30 18:40:05"` with `loc = Australia/Melbourne` → `time.Date(2026, 11, 30, 18, 40, 5, 0, loc).UTC()`.
  - `TestReadExifGPS`: `48°51'23.8"N, 2°21'7.99"E` (`{{48,1},{51,1},{238,10}}`, `{{2,1},{21,1},{799,100}}`) → `48.856611`, `2.352219` within `1e-6`; the same with `S`/`W` → both negative.
  - `TestReadExifMalformed`: empty input, a PNG, a JPEG with no APP1, an APP1 cut short, an IFD offset past the end, an entry count of 65535, a GPS denominator of 0 → no panic; fields that can't be read are zero/nil (the zero-denominator case keeps orientation).
  - `FuzzReadExif`: seeds are the fixtures above; the property is "does not panic".
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -run 'Exif' -count=1`
Expected: FAIL — undefined `ReadExif`.

- [ ] **Step 3: Implement `exif.go`.** Walk JPEG markers from SOI until SOS; every offset read is bounds-checked against the TIFF slice. Doc comment cites spec §5.1 and says why it's hand-written (no dependency for four tags).
- [ ] **Step 4: Run and see them pass**, plus `go test ./internal/apps/journal/ -run FuzzReadExif -fuzz FuzzReadExif -fuzztime 20s`: no failures.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal/exif.go internal/apps/journal/exif_test.go internal/apps/journal/imagefixtures_test.go
git commit -m "feat(journal): read orientation, date and GPS from photo EXIF"
```

---

### Task 2: Photo processing

**Files:**
- Create: `internal/apps/journal/photo.go`, `internal/apps/journal/photo_test.go`
- Modify: `go.mod`, `go.sum`, `internal/arch/arch_test.go`, `AGENTS.md`, `internal/apps/journal/imagefixtures_test.go`

**Interfaces:**
- Consumes: `ReadExif`, `Exif` (Task 1).
- Produces:
  - `type ProcessedPhoto struct { JPEG, Thumb []byte; Width, Height int; SHA256 string; Exif Exif }` — `SHA256` is the hex digest of `JPEG`; `Width`/`Height` are the stored, upright size.
  - `type PhotoError struct{ Message string }` with `Error()` returning `Message` and `Unwrap() error` returning `ErrInvalid`. Messages are the Global Constraints strings.
  - `func ProcessPhoto(data []byte, loc *time.Location) (ProcessedPhoto, error)` — size > `maxPhotoBytes` → `Photos can be up to 20 MB.`; type not one of the four → `That file isn't a JPEG, PNG, WebP or GIF image.`; `DecodeConfig` fails → `That photo couldn't be read.`; `w*h > maxPixels` → `That photo is too large to process.`; decode fails → `That photo couldn't be read.`; can't reach ≤ 1 MB → `That photo couldn't be made small enough.`
  - Constants `maxPhotoBytes`, `maxPixels`, `maxStoredBytes`, `maxPhotos` from Global Constraints.

- [ ] **Step 1: Add the dependency**

```bash
go get golang.org/x/image@latest
```
Expected: `go.mod` gains `golang.org/x/image`.

- [ ] **Step 2: Write the failing tests** in `photo_test.go` (fixtures built in Go; add `noisePNG(t, w, h)`, `transparentPNG(t, w, h)` and `hugePNGHeader(t, w, h)` — a PNG signature plus an IHDR with a correct CRC32 and nothing else — to `imagefixtures_test.go`):
  - `TestProcessPhotoTypes`: a JPEG, a PNG, a GIF and this 1×1 lossless WebP each succeed, and the output starts with `FF D8`: `UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==` (base64; if it doesn't decode with `x/image/webp`, replace it with another verified 1×1 WebP and say so in the report).
  - `TestProcessPhotoDownscales`: a 4000×3000 noise PNG → `Width, Height == 2048, 1536`, `len(JPEG) <= 1<<20`, thumbnail decodes to 640×480.
  - `TestProcessPhotoNeverUpscales`: 300×200 → 300×200, thumbnail 300×200.
  - `TestProcessPhotoOrientation`: `quadrantJPEG(64, 32)` with orientation N; result size is 64×32 for 1–4 and 32×64 for 5–8; the top-left pixel (each channel within 40) is red for 1 and 5, green for 2 and 8, white for 3 and 7, blue for 4 and 6.
  - `TestProcessPhotoDropsExif`: a JPEG with GPS EXIF → `bytes.Contains(JPEG, []byte("Exif\x00\x00")) == false` and `Exif.Lat != nil`.
  - `TestProcessPhotoFlattens`: a fully transparent 100×100 PNG → centre pixel within 6 of `#fbf9f5`.
  - `TestProcessPhotoStaysUnderCap`: 2048×2048 RGB noise → either success with `len(JPEG) <= 1<<20`, or the `couldn't be made small enough` `*PhotoError`; never a larger JPEG.
  - `TestProcessPhotoRejects`: `[]byte("hello")`, the first half of a JPEG, `hugePNGHeader(30000, 30000)`, and `make([]byte, maxPhotoBytes+1)` → `*PhotoError` with the matching message and `errors.Is(err, ErrInvalid)`.
- [ ] **Step 3: Run and see them fail**

Run: `go test ./internal/apps/journal/ -run 'ProcessPhoto' -count=1`
Expected: FAIL — undefined `ProcessPhoto`.

- [ ] **Step 4: Implement `photo.go`.** Blank-import `golang.org/x/image/webp` and `image/gif`/`image/png`; `image.DecodeConfig` first. Size the target from the decoded bounds (long edge ≤ 2048), fill an `*image.RGBA` with `#fbf9f5`, `draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)`, then apply the orientation (from `ReadExif` when the input is JPEG) with plain pixel loops. Encode loop per Global Constraints; at the 1600 step, rescale from the 2048 image. Thumbnail from the final image. Doc comment cites spec §5.1 and the "scale, then orient" deviation.
- [ ] **Step 5: Contain the dependency.** In `arch_test.go`, add `TestXImageIsContained`, shaped like `TestFSRSIsContained`: `importersOf(t, "golang.org/x/image")` must equal `[]string{"internal/apps/journal/photo.go"}`; its comment cites spec §5.1. In `AGENTS.md`'s capped-dependency list, add `` `golang.org/x/image` (contained to `internal/apps/journal/photo.go`, enforced by `TestXImageIsContained`) ``.
- [ ] **Step 6: Run and see them pass**

Run: `go test ./internal/apps/journal/ ./internal/arch/ -count=1`
Expected: PASS.

- [ ] **Step 7: Full check, commit**

```bash
git add go.mod go.sum internal/apps/journal/photo.go internal/apps/journal/photo_test.go internal/apps/journal/imagefixtures_test.go internal/arch/arch_test.go AGENTS.md
git commit -m "feat(journal): downscale photos to a small upright JPEG"
```

---

### Task 3: Place on entries

**Files:**
- Modify: `internal/apps/journal/entry.go`, `internal/apps/journal/store.go`, `internal/apps/journal/entry_test.go`, `internal/apps/journal/store_test.go`, `internal/apps/journal/search_test.go`

**Interfaces:**
- Produces:
  - `EntryInput` gains `Place, Lat, Lng string`. `EntryFields` gains `Place string; Lat, Lng *float64`. `Entry` gains `Place string; Lat, Lng *float64`.
  - `Parse` validates: place trimmed, ≤ 120 runes (`errs["place"]`); `Lat`/`Lng` both blank → nil; otherwise both must parse with `strconv.ParseFloat(s, 64)` after trimming, be finite and in range, else `errs["coords"] = "Those coordinates don't look right."`.
  - `Ops.Create`/`Ops.Update` write `location_name`, `latitude`, `longitude`; `entryColumns` and `scanEntry` read them (`sql.NullFloat64`).

- [ ] **Step 1: Write the failing tests**
  - `entry_test.go` `TestParsePlace`: a 121-rune place → `place` error; `"  Home  "` → `"Home"`; `Lat="-37.8136", Lng="144.9631"` → those values; `"0","0"` → non-nil zeros; each of `{"48.8",""}`, `{"abc","2"}`, `{"91","0"}`, `{"0","-181"}`, `{"NaN","0"}`, `{"48,85","2"}` → `coords` error.
  - `store_test.go` `TestEntryKeepsPlace`: create with place and coordinates, read back; update to blank place and nil coordinates, read back as `""`/nil.
  - `search_test.go` `TestSearchFindsPlace`: an entry with place `Kyoto` is found by `?q=kyoto` (the J1 trigger already indexes `location_name`).
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: FAIL — unknown fields `Place`, `Lat`, `Lng`.

- [ ] **Step 3: Implement** the fields, validation and column writes. `firstMessage` (handlers.go) checks `place` and `coords` after `time`.
- [ ] **Step 4: Run and see them pass**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: PASS.

- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): entries can carry a place and coordinates"
```

---

### Task 4: Photos in the store

**Files:**
- Create: `internal/apps/journal/migrations/0002_photos.sql`, `internal/apps/journal/photos.go`, `internal/apps/journal/photos_test.go`
- Modify: `internal/apps/journal/entry.go`, `internal/apps/journal/store.go`, `internal/apps/journal/view.go`, `internal/apps/journal/trash.go`, `internal/apps/journal/admin.go`, `internal/apps/journal/admin_test.go`, `internal/apps/journal/trash_test.go`, `internal/apps/journal/view_test.go`

**Interfaces:**
- Consumes: `ProcessedPhoto` (Task 2), `EntryFields` (Task 3).
- Produces:
  - Migration: the spec's `journal_photos` with `entry_id INTEGER REFERENCES journal_entries (id) ON DELETE CASCADE` (nullable; header comment explains staged uploads), `id INTEGER PRIMARY KEY AUTOINCREMENT`, `STRICT`, `idx_journal_photos_entry (entry_id, position, id)` and `idx_journal_photos_staged (created_at) WHERE entry_id IS NULL`.
  - `type Photo struct { ID, EntryID int64; Position int; Caption string; Width, Height int; SHA256 string; TakenAt *time.Time; Lat, Lng *float64 }` — never the bytes; `EntryID` 0 while staged.
  - `type PhotoInput struct { ID int64; Caption string }`. `EntryInput` and `EntryFields` gain `Photos []PhotoInput`; `Parse` trims captions and refuses more than `maxPhotos` or a caption over 200 runes, both under `errs["photos"]`.
  - `Entry` gains `Photos []Photo` (loaded by `loadEntry`, ordered by `position, id`), `LeadPhoto int64` and `PhotoCount int` (filled by `List` with correlated subqueries).
  - `func (o *Ops) AddPhoto(ctx, userID, entryID int64, p ProcessedPhoto) (Photo, error)` — `entryID` 0 stages it.
  - `func (st *Store) AddPhoto(ctx, userID int64, p ProcessedPhoto) (Photo, error)` — stages, in its own transaction.
  - `func (o *Ops) setPhotos(ctx, userID, entryID int64, in []PhotoInput) error` — for each input in order: `UPDATE … SET entry_id = ?, position = i, caption = ? WHERE id = ? AND user_id = ? AND (entry_id IS NULL OR entry_id = ?)` (zero rows is skipped, not an error); then delete this entry's photos whose ids weren't listed. `Ops.Create` calls it when `len(f.Photos) > 0`; `Ops.Update` always does.
  - `func (st *Store) PhotoData(ctx, userID, id int64, thumb bool) (data []byte, sha string, err error)` — owner only, any state; `ErrNotFound` otherwise.
  - `func (st *Store) Attachable(ctx, userID, entryID int64, ids []int64) ([]Photo, error)` — the listed photos the user may attach to `entryID` (staged, or already on it), in the order given; unknown ids left out.
  - `func (st *Store) PurgeStagedPhotos(ctx) (int, error)` — deletes `entry_id IS NULL AND created_at < now - stagedKeep`.
  - `isShort(title, body string, photos int) bool` — false whenever `photos > 0`; `newCard` passes `e.PhotoCount`.
  - `AdminStats` adds `{Label: "Photos", Value: <count>, Hint: "<N.N> MB stored"}` (bytes plus thumbnails, one decimal).

- [ ] **Step 1: Write the failing tests** in `photos_test.go` (a small `processed(t)` helper runs `ProcessPhoto` on `quadrantJPEG`):
  - `TestAddPhotoStages`: `AddPhoto` → `EntryID == 0`; `PhotoData` returns the JPEG and its sha for the owner, `ErrNotFound` for another user.
  - `TestSavePhotosWithEntry`: two staged photos, `Create` with `Photos: [{b,"second"},{a,"first"}]` → `Entry.Photos` ids `[b, a]`, captions kept, positions 0 and 1.
  - `TestUpdateReordersAndRemoves`: update listing only `[a]` → photo `b` is gone from `PhotoData`; `a` keeps its new caption.
  - `TestSetPhotosIgnoresOthers`: listing another user's staged photo, and a photo on a different entry → neither attached, neither moved, no error.
  - `TestAttachable`: returns staged and own-entry photos in the given order, omits foreign, other-entry and missing ids.
  - `TestPhotosCascade`: `DeleteForever` and `PurgeTrash` leave no photo rows behind for those entries.
  - `TestPurgeStagedPhotos`: with a pinned clock, a staged photo 25 h old goes, one 23 h old stays, an attached photo 30 days old stays.
  - `TestListLeadPhoto`: `List` fills `LeadPhoto` (position 0) and `PhotoCount`.
  - `TestParsePhotos` (`entry_test.go`): 11 photos → `photos` error with the 10-photos message; a 201-rune caption → the captions message.
  - `view_test.go`: a no-title, 20-rune entry with one photo makes a non-short card.
  - `admin_test.go`: the Photos stat counts and reports MB.
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: FAIL — undefined `AddPhoto`, `Photos`.

- [ ] **Step 3: Implement** the migration, `photos.go`, and the changes above. `PurgeTrash` needs nothing: photos cascade.
- [ ] **Step 4: Run and see them pass**, including `go test ./cmd/onsuite/ -count=1` (migration pins).
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal cmd/onsuite
git commit -m "feat(journal): store photos, staged until their entry is saved"
```

---

### Task 5: Photo routes and the staged-photo job

**Files:**
- Create: `internal/apps/journal/handlers_photos.go`, `internal/apps/journal/photo_handlers_test.go`
- Modify: `internal/apps/journal/journal.go`, `internal/apps/journal/trash.go`, `internal/apps/journal/templates/compose.html`, `internal/apps/journal/trash_test.go`, `internal/ui/toolbar_icons.go`, `internal/ui/icons_test.go`

**Interfaces:**
- Consumes: `ProcessPhoto`, `PhotoError` (Task 2); `AddPhoto`, `PhotoData`, `PurgeStagedPhotos`, `Photo` (Task 4).
- Produces:
  - Routes: `POST /photos` (multipart, one file in field `photo`), `GET /photo/{id}`, `GET /thumb/{id}`. `Mount` calls `r.RegisterBodyLimit("POST /photos", maxPhotoBytes+1<<20)`. `App` gains `photoSem chan struct{}` (capacity 2), made in `Mount`.
  - `func (a *App) processPhoto(ctx context.Context, data []byte) (ProcessedPhoto, error)` — takes a `photoSem` slot (or returns `ctx.Err()`), runs `ProcessPhoto(data, time.Local)`.
  - `func (a *App) photoRejected(w http.ResponseWriter, msg string)` — `422`, `Content-Type: text/plain; charset=utf-8`, body `msg`.
  - `type photoTile struct { ID int64; Caption string; Width, Height int; ExifDate, ExifTime, ExifLabel, ExifLat, ExifLng string }` and `func newPhotoTile(p Photo, caption string) photoTile` — EXIF date/time in local time (`2006-01-02`, `15:04`); `ExifLabel` like `30 Nov 18:40 · 48.86, 2.35` (`2 Jan 15:04` and `%.2f`; either part alone when only one exists); `ExifLat`/`ExifLng` with `%.6f`.
  - Template block `journal-photo-tile` in `compose.html`: `<div class="journal-photo" data-photo="{{.ID}}"` plus `data-exif-date|time|label|lat|lng` when set`>`, `<img src="/journal/thumb/{{.ID}}" alt="" width="{{.Width}}" height="{{.Height}}">`, `<input type="hidden" name="photo" value="{{.ID}}">`, a visually hidden `Caption` label, `<input type="text" name="caption-{{.ID}}" value="{{.Caption}}" placeholder="Caption" maxlength="200" dir="auto">`, and `<span class="journal-photo-actions" hidden>` with icon buttons `data-photo-move="-1"` (`arrow-left`, `Move earlier`), `data-photo-move="1"` (`arrow-right`, `Move later`), `data-photo-remove` (`close`, `Remove photo`). Task 6 places tiles in the composer; Task 7 wires the buttons.
  - Toolbar icons `image`, `pin` and `arrow-right` (Global Constraints) in `internal/ui/toolbar_icons.go`, with `internal/ui/icons_test.go` checking each renders an `<svg` with stroke width 1.5.
  - Second job in `Jobs`: name, description and 24 h period from Global Constraints, calling `PurgeStagedPhotos` and logging `journal purged unsaved photos`.

- [ ] **Step 1: Write the failing tests** in `photo_handlers_test.go` (use `s.UploadHX`):
  - `TestUploadPhoto`: a JPEG with date + GPS EXIF → 200, a `.journal-photo[data-photo]` with `input[name="photo"]`, `data-exif-date`, `data-exif-lat`; the store has one staged photo.
  - `TestUploadRejects`: text → 422, `text/plain`, body `That file isn't a JPEG, PNG, WebP or GIF image.`; a 21 MB body → 422 with `Photos can be up to 20 MB.`; `hugePNGHeader(30000, 30000)` → 422 with the too-large message. No photo row after any of them.
  - `TestServePhoto`: owner gets 200, `image/jpeg`, the ETag, `Cache-Control`, `nosniff`; repeating with `If-None-Match` → 304 and an empty body; `/thumb/` has the `-t` ETag; Bob gets 404 for Alice's photo; `/photo/abc` and `/photo/0` 404; a trashed entry's photo still serves to its owner.
  - `trash_test.go` `TestJobs`: two jobs, names and descriptions exactly as in Global Constraints.
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: FAIL — 404 on `/journal/photos`.

- [ ] **Step 3: Implement.** Icons first (the tile uses them). Upload: `r.ParseMultipartForm(1 << 20)` (a `*http.MaxBytesError` → the 20 MB message), `FormFile("photo")`, `header.Size > maxPhotoBytes` → the same message, `io.ReadAll` through `http.MaxBytesReader(w, file, maxPhotoBytes)`; a `*PhotoError` → `photoRejected`; render `journal-photo-tile` as a fragment. Serve: as Books' `cover`.
- [ ] **Step 4: Run and see them pass**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: PASS.

- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui
git commit -m "feat(journal): upload and serve photos; clear unsaved uploads daily"
```

---

### Task 6: Composer — Place and Photos

**Files:**
- Modify: `internal/apps/journal/compose.go`, `internal/apps/journal/templates/compose.html`, `internal/apps/journal/compose_test.go`, `internal/ui/static/app.css`

**Interfaces:**
- Consumes: `photoTile`, `newPhotoTile` (Task 5); `Attachable`, `PhotoInput` (Task 4); `Place`/`Lat`/`Lng` (Task 3).
- Produces:
  - `composeView` gains `Photos []photoTile` and `Coords string` (`%.4f, %.4f` of the input's coordinates, `""` when blank or unparsable). `DetailsOpen` also when `place`, `coords` or `photos` has an error.
  - `formInput` reads `place`, `lat`, `lng`, every `photo` value in order (non-positive or non-numeric skipped) and `caption-<id>` for each.
  - Re-rendering a refused form builds tiles from `Attachable(ctx, userID, id, ids)` with the captions typed; `composeEdit` builds them from `e.Photos`.

- [ ] **Step 1: Write the failing tests** in `compose_test.go`:
  - `TestComposerHasPlaceAndPhotos`: `/journal/new` has `#journal-place[name="place"]`, `input[name="lat"]`, `input[name="lng"]`, `button[data-geo]`, `#journal-photo-input`, `label.journal-photo-btn`, `.journal-exif`; `#journal-photo-input` has no `name`.
  - `TestCreateWithPhotosAndPlace`: two uploads, then POST `/journal/new` with `photo=b`, `photo=a`, `caption-a=Low tide`, `place=Home`, `lat=-37.8`, `lng=144.9` → 303 to the entry; the entry has photos `[b, a]`, caption `Low tide` on `a`, place and coordinates.
  - `TestRefusedSaveKeepsPhotos`: same with an empty body → 422; two tiles in order, `caption-a` value `Low tide`, `details.journal-details[open]` absent (body error), and `Write something first.` shown.
  - `TestEditRemovesPhotoOnSave`: entry with photos `a, b`; GET edit shows both tiles; POST listing only `a` → `b` gone.
  - `TestSaveIgnoresForeignPhoto`: Alice's form listing Bob's staged photo → 303, Alice's entry has no photos, Bob's photo still staged.
  - `TestSaveAfterStagedPurge`: a listed staged photo deleted before Save → entry saved, no photos, 303.
  - `TestBadCoordsOpenDetails`: `lat=91&lng=0` → 422, `details.journal-details[open]`, `Those coordinates don't look right.`
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: FAIL.

- [ ] **Step 3: Implement the template.** In the Details grid, after Tags:
  - **Place:** `<label for="journal-place">Place</label>` and a cell with `<input type="text" id="journal-place" name="place" maxlength="120" dir="auto">`, an icon button `data-geo` (`pin`, `Use current location`, `hidden`), `<input type="hidden" name="lat" value="{{.In.Lat}}">`, `<input type="hidden" name="lng" value="{{.In.Lng}}">` (the place input's value is `{{.In.Place}}`), `<span class="journal-coords"{{if not .Coords}} hidden{{end}}><span data-coords-text>{{.Coords}}</span> · <button type="button" class="journal-link-btn" data-coords-clear hidden>Clear coordinates</button></span>`, `<span class="journal-geo-status" role="status"></span>`, and the `place`/`coords` errors.
  - **Photos:** a `<span class="journal-details-label">Photos</span>` and a cell with `<div class="journal-photos" id="journal-photos">` holding the tiles and `<label for="journal-photo-input" class="journal-photo-add" aria-label="Add photo" title="Add photo" hidden>{{ticon "plus"}}</label>`, then `<input type="file" id="journal-photo-input" class="visually-hidden" accept="image/jpeg,image/png,image/webp,image/gif" multiple hidden>`, `<div class="journal-exif" hidden><span data-exif-text></span> <button type="button" class="journal-link-btn" data-exif-apply>Apply</button> <span class="journal-exif-detail"></span></div>`, and the `photos` error.
  - **Tiles** use Task 5's `journal-photo-tile` block unchanged.
  - **Bottom bar:** `<label for="journal-photo-input" class="journal-icon-btn journal-photo-btn" aria-label="Add photo" title="Add photo" hidden>{{ticon "image"}}</label>` before Preview.
  - **CSS:** tiles 64 px wide, 4:3, `object-fit: cover`, hairline border, caption input under each; the EXIF chip per mockup §3 (`.exif`: wine border and soft fill, via the page's swatch tokens); `[hidden]` rules for every element above that sets `display`.
- [ ] **Step 4: Implement `compose.go`** per Interfaces.
- [ ] **Step 5: Run and see them pass**, then the full check, and commit

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): place and photos in the composer's details"
```

---

### Task 7: Composer script — photos, EXIF chip, location

**Files:**
- Modify: `internal/apps/journal/static/journal.js`, `internal/apps/journal/script_test.go`

**Interfaces:**
- Consumes: Task 6's markup; `X-CSRF-Token` header (`web.CSRFHeader`) with the form's `{{csrfField}}` value.
- Produces: functions `photos`, `exifChip`, `place` (named so `TestJournalScriptIsServed` can list them); `drafts` and `detailsSummary` extended.

- [ ] **Step 1: Extend the test**: `TestJournalScriptIsServed` also requires `photos`, `exifChip`, `place`. Run it, see it fail.
- [ ] **Step 2: `photos()`** — unhides `.journal-photo-btn`, `.journal-photo-add`, every `.journal-photo-actions`. On the file input's `change`: opens Details; for each file, in order, skips it with the notice `An entry can have up to 10 photos.` once 10 tiles exist; otherwise inserts a pending tile (`.journal-photo.journal-photo-pending`, text `Adding…`) before the add tile and POSTs `FormData{photo: file}` with `fetch` (`credentials: "same-origin"`, the CSRF header), one at a time. A 200 replaces the pending tile with the response HTML and hands the tile to `exifChip`; a 422 with `text/plain` removes it and shows the response text via `OnSuite.notices`; anything else removes it and shows `Couldn't add that photo. Try again.` (offline: `You're offline: couldn't add the photo.`). Resets the input's value afterwards. Delegated clicks: `data-photo-move` swaps the tile with its previous/next `.journal-photo` sibling; `data-photo-remove` removes the tile. After each change, dispatch `input` on the form.
- [ ] **Step 3: `exifChip(tile)`** — when the tile has `data-exif-date` or `data-exif-lat`, set `[data-exif-text]` to the right variant (`Photo has date & place — `, `Photo has a date — `, `Photo has a place — `), `.journal-exif-detail` to `data-exif-label`, and show the chip. Apply: date/time into `#journal-date`/`#journal-time` and coordinates into `lat`/`lng` (place name untouched), update the coordinates text, dispatch `input` and `change` on each changed field (meta line and draft follow), hide the chip. A later tile with EXIF replaces the chip's subject.
- [ ] **Step 4: `place()`** — shows `[data-geo]` when `navigator.geolocation` exists, and `[data-coords-clear]`. Pin: status `Finding your location…`, `getCurrentPosition` (`{enableHighAccuracy: false, timeout: 15000, maximumAge: 60000}`); success writes `lat`/`lng` rounded to 6 places, sets `[data-coords-text]` to 4 places, shows `.journal-coords`, clears the status; `PERMISSION_DENIED` → `Location permission was denied.`; other errors → `Couldn't find your location.` Clear empties both, hides `.journal-coords`. Dispatch `input` after changes.
- [ ] **Step 5: Drafts and summary.** `fields`/`snapshot` and the restore list gain `place`, `lat`, `lng`; a restored draft with coordinates updates the coordinates text. The Details summary becomes the set parts joined by ` · `: place name, `N tag(s)`, `N photo(s)` (e.g. `Home · 2 tags · 1 photo ▸`), else `Details ▸`; it updates on place input and after photo changes.
- [ ] **Step 6: Check in the browser.** Build the binary into the scratchpad, add a temporary `onsuite-journal-j2` entry to the main checkout's `.claude/launch.json` (port 8096, scratchpad data dir), seed, and with `preview_start`: upload two photos (one with EXIF GPS), reorder, caption, Apply, use Clear coordinates, save; edit, remove one, Cancel, confirm it's still there; edit, remove, Save, confirm it's gone. Note in the report what was checked; the entry is removed after merge.
- [ ] **Step 7: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): add, order and caption photos; apply photo EXIF; use current location"
```

---

### Task 8: Reading view and timeline

**Files:**
- Modify: `internal/apps/journal/handlers_trash.go` (`read`, `entryView`), `internal/apps/journal/view.go` (`Card`), `internal/apps/journal/templates/entry.html`, `internal/apps/journal/templates/journal.partial.html`, `internal/apps/journal/static/journal.js`, `internal/ui/static/app.css`, `internal/apps/journal/handlers_test.go`, `internal/apps/journal/script_test.go`

**Interfaces:**
- Consumes: `Entry.Photos`, `Entry.LeadPhoto`, `Entry.Place` (Tasks 3–4).
- Produces: `entryView` gains `Place string; Photos []Photo`; `Card` gains `Place string; Lead int64`; script function `lightbox`.

- [ ] **Step 1: Write the failing tests** (`handlers_test.go`):
  - `TestReadingViewOnePhoto`: one captioned photo → `figure.journal-hero img[src="/journal/photo/<id>"]` with `width`/`height`, `figcaption` text = caption, the image wrapped in `a[data-lightbox]` whose `href` is the same URL.
  - `TestReadingViewPhotoGrid`: three photos → `.journal-photo-grid` with three `a[data-lightbox]` pointing at `/journal/photo/<id>` and `img` sources `/journal/thumb/<id>`, in position order; alt is the caption, or `Photo` when blank.
  - `TestReadingViewPlace`: the kicker contains the place name; no place → no extra span.
  - `TestLightboxOutsideStack`: `dialog.journal-lightbox` exists and is not inside `.stack`.
  - `TestTimelinePhotoCard`: a no-title short entry with a photo shows `Read entry →` and `img[src="/journal/thumb/<lead>"]`; the meta line contains the place.
  - `script_test.go`: `lightbox` listed.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** Reading view: hero for one photo, grid otherwise, between the title and the prose; place appended to the kicker as its own span. Lightbox `<dialog class="journal-lightbox" aria-label="Photo">` with a `close` icon button (`aria-label="Close"`), an `img`, and a caption `<p dir="auto">`, placed after `.journal-page` (outside `.stack`). `lightbox()`: a click on `a[data-lightbox]` fills and `showModal()`s it, a click on the backdrop or the close button closes it; Esc is native. Timeline: long cards with `Lead` lay out text left, a 4:3 thumbnail right (mockup §1 `.lead`, stacked under 640 px); place joins the time in `.journal-meta` as `21:12 · Home`.
- [ ] **Step 4: Run and see them pass**; check both in the browser at desktop and 375 px (no horizontal scroll) on the demo from Task 7.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): photos and place in the reading view and timeline"
```

---

### Task 9: Quick capture with one photo

**Files:**
- Modify: `internal/apps/journal/handlers.go` (`quick`), `internal/apps/journal/journal.go` (body limit), `internal/apps/journal/templates/journal.partial.html` (`journal-quick`), `internal/apps/journal/static/journal.js`, `internal/apps/journal/handlers_test.go`, `internal/apps/journal/script_test.go`

**Interfaces:**
- Consumes: `processPhoto`, `photoRejected` (Task 5); `Ops.AddPhoto` (Task 4).
- Produces: `POST /quick` accepts multipart with an optional `photo` part; `Mount` registers `r.RegisterBodyLimit("POST /quick", maxPhotoBytes+1<<20)`; script function `quickPhoto`.

- [ ] **Step 1: Write the failing tests** (add a `postMultipart(t, s, sess, path string, fields url.Values, file []byte) *httptest.ResponseRecorder` helper building the body with the session's CSRF token, `HX-Request` set when asked):
  - `TestQuickWithPhoto`: body `Pillow fort.` and a JPEG → 303; the new entry has one photo and shows as a long card.
  - `TestQuickWithoutPhotoStillWorks`: the J1 urlencoded post still works (existing tests stay green).
  - `TestQuickBadPhoto`: text as the photo → no entry created; without htmx, 422 with the timeline and `That file isn't a JPEG, PNG, WebP or GIF image.` in `.journal-error`, the typed body kept; with htmx, 422 `text/plain` with that message.
  - `TestQuickFormMultipart`: `form#journal-quick[enctype="multipart/form-data"][hx-encoding="multipart/form-data"]` with `input[type="file"][name="photo"]` and `label.journal-quick-photo`.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** In `quick`: `ParseMultipartForm(1 << 20)` (accept `http.ErrNotMultipart`); read the optional `photo` as Task 5 does and process it **before** the transaction; `Store.Do` creates the entry and `AddPhoto(ctx, userID, e.ID, p)`. Template: an icon-only `<label class="journal-icon-btn journal-quick-photo" aria-label="Add photo" title="Add photo">{{ticon "image"}}<input type="file" name="photo" accept="image/jpeg,image/png,image/webp,image/gif" class="visually-hidden"></label>` and `<span class="journal-quick-file" hidden></span>` in `.journal-quick-foot`. `quickPhoto()`: shows the chosen file's name with a `close` icon button (`aria-label="Remove photo"`) that clears the input; cleared again after a successful swap. `notices()` shows a 422 `text/plain` response's text for the quick form.
- [ ] **Step 4: Run and see them pass**; try it in the browser on the demo.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): attach a photo to a quick capture"
```

---

### Task 10: Guide, demo photos, docs

**Files:**
- Modify: `docs/user/journal.md`, `docs/screenshots/seed/journal.go`, `internal/apps/journal/journal.go` (package doc if it lists files), `docs/developers/repository-layout.md` (if it lists Journal's files)

- [ ] **Step 1: User guide.** Add **Photos** (adding from the composer or quick capture, captions, order, removing — changes apply on Save; 10 per entry, 20 MB each, stored as a smaller copy, the original isn't kept, location and camera details are removed from the image; the "Photo has date & place" offer) and **Place** (typing a name; Use current location needs the browser's permission and an `https` address or `localhost`; coordinates are kept but no map yet; Clear coordinates). Keep J1's tone; no personal details.
- [ ] **Step 2: Demo photos.** In the seed, generate two images in Go (a soft sky-and-sea gradient, a warm paper-and-shadow gradient; no binary files committed), run them through `journal.ProcessPhoto`, and attach one to an existing titled entry and three to another with generic captions (`Low tide, just after lunch.` and the like); give two entries a place (`Home`, `Train home`). Fix the follow-up #652 spelling while here: `favorite` → `favourite`.
- [ ] **Step 3: Run** `go test ./... -count=1` and the screenshot seed's own test if it has one.
- [ ] **Step 4: Full check, commit**

```bash
git add docs internal/apps/journal
git commit -m "docs(journal): photos and place in the guide and demo"
```

---

### Task 11: Final browser pass and PR

- [ ] **Step 1:** On the demo (Task 7), check at desktop and 375 px, light and dark: composer at rest and with Details open (tiles, chip, coords), full screen with photos, reading view hero and grid and lightbox, timeline long card with thumbnail, quick capture with a photo. Screenshots for the PR.
- [ ] **Step 2:** Open the PR `feat(journal): ON Journal J2 — photos & place` as `iliafrenkel-claude`, body listing what's in J2 and the Decisions and Deviations above. #652 stays open (only its spelling item is done here); the PR body says so.
