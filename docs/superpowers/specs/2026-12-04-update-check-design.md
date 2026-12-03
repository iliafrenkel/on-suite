# Admin update check

Date: 2026-12-04. Issue: #640. Status: approved design.

## Why

PR #639 added an in-app **What's new** changelog so users see what changed *after* their server is upgraded. Admins still have no way inside ON Suite to know that a newer release exists upstream and it is time to upgrade.

## Goals

- Periodically check GitHub for the latest ON Suite release (`api.github.com/repos/iliafrenkel/on-suite/releases/latest`) and cache the result in memory.
- Notify **admins only** when a newer release is available: a quiet dot on **Admin** in the sidebar, plus a notice on `/admin` with the new version and a link to its GitHub release notes.
- Give operators a clear server-level off switch (`-check-updates` / `ONSUITE_CHECK_UPDATES`, on by default), documented in the self-hosting guide since this is the first time the server contacts GitHub on its own.
- Never check on `dev` builds (or any non-release build string).
- Surface check failures in `/admin#jobs` (the job's `failed` badge and error text) and logs, without breaking any page or clearing a previously cached update.

## Non-goals

- Persisting the cached release in SQLite. Missing a new version for up to a day after a restart is acceptable; an admin can trigger the job on demand from `/admin/jobs`.
- An interactive UI toggle in `/admin`. Whether the server checks GitHub is a deployment choice changed rarely via flag/env and restart, keeping `/admin` strictly read-only.
- Auto-updating the binary or downloading release archives.
- Notifying non-admin users.

## Approaches

**Structure and shell wiring**
- **A (picked): Dedicated leaf package (`internal/platform/updatecheck`) + `render.Options` hook.** A zero-internal-import leaf package owns GitHub fetching, semver comparison, and the in-memory cache. `cmd/onsuite` injects `UpdateAvailable func() bool` into `render.Options` (matching `AssetURL` and `CSRFFieldName` in `PATTERNS.md`) so `Renderer.Page` sets `Shell.UpdateAvailable` whenever `Shell.IsAdmin` is true, and injects `LatestRelease` into `admin.Deps`. Zero changes to `app.Deps` or any app.
- **B: `web.Stack` middleware + request context.** Rejected: spreads plumbing across `web`, `app`, and `cmd/onsuite`, and pages that construct `render.Shell` directly (error pages) would not receive it automatically.

**Off switch**
- **A (picked): `-check-updates` bool (default `true`) / `ONSUITE_CHECK_UPDATES`.** Matches `-secure-cookies`, parses with `envBool` (rejecting typos at startup), and appears automatically in `/admin#settings`.
- **B: `-update-check on|off`.** Rejected: `-check-updates` bool reads more naturally for a yes/no behavior toggle.

## Design

### Config (`internal/platform/config`)

- Add `CheckUpdates bool` to `Config`, defaulting to `true`.
- Flag `-check-updates` with usage `"check GitHub once a day for newer ON Suite releases"`, environment variable `ONSUITE_CHECK_UPDATES` parsed with `envBool`.
- Add `check-updates` to `settingSpecs` and `collectSettings` so it appears in `/admin#settings` with its live value and source.

### Checker (`internal/platform/updatecheck`)

A leaf package with no internal module imports (pinned in `internal/arch/arch_test.go`):

- **Semver parsing (`ParseVersion` / `IsReleaseVersion`):** Strips an optional leading `v` and requires exactly three dot-separated non-negative integers (`major.minor.patch`, no prerelease or build suffix). `"dev"`, empty strings, and `git describe` strings like `v6.5.0-3-gabcdef` are not release versions and never trigger checks.
- **`Checker`:** Constructed with `New(currentVersion string, opts ...Option)` where options allow overriding the endpoint URL and `*http.Client` in tests. Defaults to:
  - Endpoint: `https://api.github.com/repos/iliafrenkel/on-suite/releases/latest`
  - Client: `&http.Client{Timeout: 10 * time.Second}`
- **`Check(ctx context.Context) error`:**
  - If the running version is not a valid release version, returns `nil` without making an HTTP request.
  - Sends `GET` with `Accept: application/vnd.github+json` and `User-Agent: on-suite/<currentVersion>`.
  - Reads at most 1 MiB of the response body. Non-200 responses (including 403/429 rate limits) return an error without touching the cache.
  - Decodes `{tag_name, html_url, draft, prerelease}`.
  - A release where `draft` or `prerelease` is true is treated like a failed check: it returns an error and leaves any previously cached release intact. (`/releases/latest` never returns these in practice; this pins one expected result for the tests.)
  - Validates that `html_url` parses as an `https` URL whose host is exactly `github.com`; anything else is an error.
  - Parses `tag_name` as `X.Y.Z`. If `latest > current`, stores `Release{Version: "X.Y.Z", URL: html_url}` under a `sync.RWMutex`. If `latest <= current`, clears the cached release.
  - Any fetch, status, or parse error leaves any previously cached release intact and returns the error.
- **Readers:**
  - `Latest() (Release, bool)` returns the cached newer release (if any).
  - `HasUpdate() bool` returns whether a newer release is cached.

### Job registration (`cmd/onsuite`)

- In a new `registerUpdateCheck` function called from `serve.go` (not `registerMaintenance`, whose jobs all share `cfg.BackupInterval` and are all turned off by `--backup-interval 0`): when `cfg.CheckUpdates && updatecheck.IsReleaseVersion(version)`, construct `checker := updatecheck.New(version)` and register a job in `jobs.Registry`:
  - Name: `"check for updates"`
  - Description: `"Checks GitHub for a newer ON Suite release and caches the result in memory."`
  - Interval: `24 * time.Hour`
  - Closure: calls `checker.Check(ctx)`; on error, logs `log.Warn("update check failed", "error", err)` and returns `err` so `/admin#jobs` shows the `failed` badge and reason.
- When `cfg.CheckUpdates` is `false` or `version` is not a release version (such as `"dev"`), no checker is created and the job is not registered at all — matching `sweep expired AI tokens` when MCP is off. No outbound request to GitHub can happen, even via `/admin/jobs`.
- When registered, `jobs.Registry` runs the first scheduled check after 24 hours, and an admin can run it immediately with **Run now** on `/admin/jobs`.

### Shell and admin wiring

- **`render.Shell`:** Add `UpdateAvailable bool`.
- **`render.Options`:** Add optional `UpdateAvailable func() bool`.
- **`render.Renderer.Page`:** When `p.Shell.IsAdmin && !p.Shell.UpdateAvailable && r.updateAvailable != nil`, set `p.Shell.UpdateAvailable = r.updateAvailable()`. Non-admins never see it, and tests can still populate `Shell.UpdateAvailable` directly.
- **`admin.Deps` & `admin.Report`:**
  - Add optional `LatestRelease func() (version, url string, ok bool)` to `admin.Deps`.
  - Add `Update UpdateInfo` (`Version string`, `URL string`) to `admin.Report`, populated in `collect` when `d.LatestRelease` returns `ok == true`.
- **`cmd/onsuite/stack.go`:** Add optional `UpdateChecker *updatecheck.Checker` to `stackDeps`. When non-nil, pass `checker.HasUpdate` to `render.Options.UpdateAvailable` and a closure calling `checker.Latest()` to `admin.Deps.LatestRelease`.

### UI (`base.html`, `admin.html`, `app.css`)

- **Sidebar badge (`base.html`):** Inside the admin-only sidebar link (`/admin/`), when `.Shell.UpdateAvailable` is true, render a small accent dot (matching `.whats-new-dot`) with `<span class="visually-hidden"> (update available)</span>`. Style it in `app.css` so it sits cleanly at the trailing edge of the expanded sidebar item and stays visible when the sidebar is collapsed (`[data-collapsed]`), in both light and dark themes.
- **`/admin` notice (`admin.html`):** Right below the intro line and above `.admin-nav`, when `.Data.Update.Version` is non-empty, render a quiet `.notice` paragraph:
  `ON Suite X.Y.Z is available.` followed by `<a href="{{.Data.Update.URL}}" target="_blank" rel="noopener noreferrer">Release notes →</a>`.

### Documentation

- **`docs/self-hosting/deploying.md`:** Add an **Update checks** section explaining that release builds contact `api.github.com` once a day, that only the standard HTTPS request with `User-Agent: on-suite/<version>` is sent, and how to turn it off with `--check-updates=false` or `ONSUITE_CHECK_UPDATES=false`. It also notes that only builds whose version is a plain `X.Y.Z` (optionally `v`-prefixed) check: dev builds, and self-built binaries whose `git describe` version is not exactly on a tag (such as `v7.2.0-3-gabcdef`), never contact GitHub.
- **`docs/user/admin.md`:** Mention the sidebar badge and `/admin` update notice under **What the admin page shows**, and add **check for updates** to the background jobs list.

### Testing

- **`internal/platform/updatecheck`:**
  - Semver parsing and ordering (`dev`, empty, `v`-prefixed, `git describe` suffixes, major/minor/patch comparisons).
  - `httptest.Server` cases: newer release cached, same/older release clears cache, draft/prerelease returns an error and keeps the prior cache, non-`https` or non-`github.com` `html_url` rejected, non-200 / rate-limit / network / malformed JSON errors return an error and keep the prior cache intact, non-release running version makes zero requests.
  - Concurrent `Check` and `Latest`/`HasUpdate` calls under `-race`.
- **`internal/platform/config`:** Default `true`, `-check-updates=false`, `ONSUITE_CHECK_UPDATES=false`, invalid env value rejected, entry present in `Settings()`.
- **`internal/platform/render`:** Admin sidebar dot renders when `UpdateAvailable` is true (both direct field and `Options.UpdateAvailable` hook); never renders for non-admins or logged-out visitors.
- **`internal/platform/admin`:** Notice and release-notes link render when `LatestRelease` returns a release; absent otherwise.
- **`cmd/onsuite`:** `registerUpdateCheck` registers the job only when `CheckUpdates` is true and `version` is a release version; absent when disabled or on `dev`; still registered with `--backup-interval 0`.
- **`internal/arch`:** Pin `internal/platform/updatecheck` as a leaf package (no internal imports) and include it in `TestScanSeesTheRealTree`.
