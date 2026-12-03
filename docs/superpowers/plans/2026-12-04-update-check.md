# Admin Update Check Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Notify ON Suite admins via a sidebar dot and a notice on `/admin` when a newer GitHub release is available upstream, backed by a daily background job and a `-check-updates` / `ONSUITE_CHECK_UPDATES` off switch.

**Architecture:** A new zero-internal-import leaf package `internal/platform/updatecheck` fetches GitHub's latest release API, parses strict `X.Y.Z` semver, and caches any newer release in memory. `cmd/onsuite` registers a daily `"check for updates"` job in its own `registerUpdateCheck` function (only when `-check-updates` is true and the running version is a valid release version) and wires the checker into `render.Options.UpdateAvailable` (populated only when `Shell.IsAdmin` is true) and `admin.Deps.LatestRelease`.

**Tech Stack:** Go stdlib (`net/http`, `encoding/json`, `net/url`, `sync`, `html/template`), existing `config`, `jobs`, `render`, `admin`, and `internal/ui` CSS/templates. Zero new third-party dependencies.

**Spec:** `docs/superpowers/specs/2026-12-04-update-check-design.md`

## Global Constraints

- Pure Go, no CGO, no new third-party dependencies, no JS build step, no inline `<script>` or `style=`.
- `internal/platform/updatecheck` must be a leaf package with zero internal module imports (enforced by `internal/arch/arch_test.go`).
- `internal/platform/render` must not import `web`, `app`, `auth`, or `updatecheck`; it receives an injected `UpdateAvailable func() bool` on `render.Options`.
- `admin` remains strictly read-only; no interactive toggle is added.
- Non-release versions (`"dev"`, empty, or `git describe` strings like `v7.2.0-3-gabcdef`) never contact GitHub.
- Full CI check (`gofmt -l .`, `go vet ./...`, `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`, `go mod tidy && git diff --exit-code go.mod go.sum`, `go test ./... -race -count=1`) must pass.

## Review Focus

- **Lookalike or non-exact `html_url` host** (e.g. `https://github.com.evil.example/a`, `http://github.com/a`, `https://github.com:8443/a`) — must be rejected as an error and leave any cached release intact (pinned in Task 2).
- **Oversized response body (> 1 MiB)** — must fail with an error rather than allocating unbounded memory or truncating silently (pinned in Task 2).
- **Multi-digit semver ordering and invalid versions** (e.g. `6.10.0 > 6.9.0`, `10.0.0 > 9.9.9`, rejecting negative numbers, prerelease suffixes, or extra dots) — must compare numerically, not lexicographically (pinned in Task 2).
- **Non-admin or logged-out visitor when an update is available** — `Renderer.Page` must never set `Shell.UpdateAvailable` or render the badge for non-admins (pinned in Task 3).
- **`--backup-interval 0` with `-check-updates=true`** — disabling internal maintenance backups must not disable the `"check for updates"` job (pinned in Task 5).

---

## File Structure

- Modify: `internal/platform/config/config.go` — add `CheckUpdates bool` (default `true`), `-check-updates` flag, `ONSUITE_CHECK_UPDATES` env var, `settingSpecs` + `collectSettings`.
- Modify: `internal/platform/config/config_test.go` — update `TestEverySettingIsDescribed` and add `TestParseCheckUpdates`.
- Create: `internal/platform/updatecheck/updatecheck.go` — `Release`, `Checker`, `New`, `WithEndpoint`, `WithClient`, `ParseVersion`, `IsReleaseVersion`, `Check`, `Latest`, `HasUpdate`.
- Create: `internal/platform/updatecheck/updatecheck_test.go` — unit tests for semver, HTTP fetching, error/cache preservation, and race safety.
- Modify: `internal/arch/arch_test.go` — pin `internal/platform/updatecheck` as a leaf package and include it in `TestScanSeesTheRealTree`.
- Modify: `internal/platform/render/render.go` — add `Shell.UpdateAvailable`, `Options.UpdateAvailable`, populate in `Renderer.Page` for admins.
- Modify: `internal/platform/render/render_test.go` — test admin/non-admin/logged-out badge rendering via both `Shell` and `Options`.
- Modify: `internal/ui/templates/base.html` — render the update badge dot on the Admin sidebar link when `.Shell.UpdateAvailable` is true.
- Modify: `internal/ui/static/app.css` — position the dot cleanly in expanded, collapsed (`[data-collapsed]`), and narrow-viewport drawer sidebar states.
- Modify: `internal/platform/admin/admin.go` — add `LatestRelease func() (string, string, bool)` to `Deps`, `UpdateInfo` and `Report.Update`, populate in `collect`.
- Modify: `internal/platform/admin/admin_test.go` — test `/admin` update notice present when available and absent otherwise.
- Modify: `internal/ui/templates/admin.html` — render the quiet `.notice` banner with version and GitHub release-notes link when `.Data.Update.Version` is non-empty.
- Create: `cmd/onsuite/updatecheck.go` — `registerUpdateCheck` helper that creates the checker and registers `"check for updates"` when enabled on a release build.
- Create: `cmd/onsuite/updatecheck_test.go` — tests for `registerUpdateCheck` (enabled, disabled, dev, `--backup-interval 0`) and `buildStack` wiring.
- Modify: `cmd/onsuite/serve.go` — call `registerUpdateCheck` and pass the checker into `stackDeps`.
- Modify: `cmd/onsuite/stack.go` — add `UpdateChecker *updatecheck.Checker` to `stackDeps`, wire `render.Options.UpdateAvailable` and `admin.Deps.LatestRelease`.
- Modify: `docs/self-hosting/deploying.md` — add **Update checks** section.
- Modify: `docs/user/admin.md` — document the sidebar badge, `/admin` update notice, and `check for updates` job.

---

### Task 1: Add `-check-updates` / `ONSUITE_CHECK_UPDATES` to `config`

**Files:**
- Modify: `internal/platform/config/config.go:21-35,98-112,150-161,190-215,250-305`
- Test: `internal/platform/config/config_test.go:309-332,420-444`

**Interfaces:**
- Consumes: existing `envBool` helper in `internal/platform/config/config.go`
- Produces: `config.Config.CheckUpdates bool` (default `true`), flag `-check-updates`, env `ONSUITE_CHECK_UPDATES`, included in `config.Config.Settings()`

- [ ] **Step 1: Write the failing tests in `internal/platform/config/config_test.go`**

Update `TestEverySettingIsDescribed` to include `"check-updates"` at the end of `want`, and append `TestParseCheckUpdates` at the end of `internal/platform/config/config_test.go`:

```go
func TestParseCheckUpdates(t *testing.T) {
	t.Run("defaults to true", func(t *testing.T) {
		c, err := Parse(nil, nil, io.Discard)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if !c.CheckUpdates {
			t.Error("CheckUpdates = false, want true by default")
		}
		s := settingFor(t, c, "check-updates")
		if s.Value != "true" || s.Default != "true" || s.Source != SourceDefault {
			t.Errorf("setting = %+v, want Value=true Default=true Source=default", s)
		}
	})

	t.Run("flag disables it", func(t *testing.T) {
		c, err := Parse([]string{"-check-updates=false"}, nil, io.Discard)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if c.CheckUpdates {
			t.Error("CheckUpdates = true, want false")
		}
		s := settingFor(t, c, "check-updates")
		if s.Value != "false" || s.Source != SourceFlag {
			t.Errorf("setting = %+v, want Value=false Source=flag", s)
		}
	})

	t.Run("env disables it", func(t *testing.T) {
		c, err := Parse(nil, mcpEnv(map[string]string{"ONSUITE_CHECK_UPDATES": "false"}), io.Discard)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if c.CheckUpdates {
			t.Error("CheckUpdates = true, want false")
		}
		s := settingFor(t, c, "check-updates")
		if s.Value != "false" || s.Source != SourceEnv {
			t.Errorf("setting = %+v, want Value=false Source=env", s)
		}
	})

	t.Run("flag beats env", func(t *testing.T) {
		c, err := Parse([]string{"-check-updates=true"}, mcpEnv(map[string]string{"ONSUITE_CHECK_UPDATES": "false"}), io.Discard)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if !c.CheckUpdates {
			t.Error("CheckUpdates = false, want true when flag overrides env")
		}
	})

	t.Run("invalid env fails", func(t *testing.T) {
		if _, err := Parse(nil, mcpEnv(map[string]string{"ONSUITE_CHECK_UPDATES": "nope"}), io.Discard); err == nil {
			t.Fatal("invalid ONSUITE_CHECK_UPDATES must fail")
		}
	})
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/platform/config/... -run "TestEverySettingIsDescribed|TestParseCheckUpdates" -v`
Expected: FAIL (compile error: `c.CheckUpdates undefined`).

- [ ] **Step 3: Implement `CheckUpdates` in `internal/platform/config/config.go`**

1. In `const (...)`: add `defaultCheckUpdates = true`.
2. In `settingSpecs`: add `{"check-updates", "ONSUITE_CHECK_UPDATES", strconv.FormatBool(defaultCheckUpdates)}`.
3. In `type Config struct`: add:
```go
	// CheckUpdates controls whether release builds query GitHub once a day for
	// a newer ON Suite release (spec 2026-12-04-update-check-design.md).
	CheckUpdates bool
```
4. In `Parse`: parse `checkUpdatesDefault, err := envBool(getenv, "ONSUITE_CHECK_UPDATES", defaultCheckUpdates)` (returning `Config{}, err` on error), define `fs.BoolVar(&c.CheckUpdates, "check-updates", checkUpdatesDefault, "check GitHub once a day for newer ON Suite releases")`.
5. In `collectSettings`'s `live` map: add `"check-updates": strconv.FormatBool(c.CheckUpdates)`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/platform/config/... -race -count=1 -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/platform/config/config.go internal/platform/config/config_test.go
git commit -m "feat(platform): add -check-updates / ONSUITE_CHECK_UPDATES config setting"
```

---

### Task 2: Create `internal/platform/updatecheck` leaf package and arch test

**Files:**
- Create: `internal/platform/updatecheck/updatecheck.go`
- Create: `internal/platform/updatecheck/updatecheck_test.go`
- Modify: `internal/arch/arch_test.go:227-246,335-360`

**Interfaces:**
- Consumes: Go stdlib only (`context`, `encoding/json`, `errors`, `fmt`, `io`, `net/http`, `net/url`, `strconv`, `strings`, `sync`, `time`)
- Produces:
  - `type Release struct { Version string; URL string }`
  - `type Version struct { Major, Minor, Patch int }`
  - `func ParseVersion(s string) (Version, bool)`
  - `func IsReleaseVersion(s string) bool`
  - `type Option func(*Checker)`
  - `func WithEndpoint(url string) Option`
  - `func WithClient(c *http.Client) Option`
  - `type Checker struct`
  - `func New(currentVersion string, opts ...Option) *Checker`
  - `func (c *Checker) Check(ctx context.Context) error`
  - `func (c *Checker) Latest() (Release, bool)`
  - `func (c *Checker) HasUpdate() bool`

- [ ] **Step 1: Write the failing tests in `internal/platform/updatecheck/updatecheck_test.go`**

```go
package updatecheck_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/platform/updatecheck"
)

func TestParseVersion(t *testing.T) {
	valid := []struct {
		in      string
		major   int
		minor   int
		patch   int
		normStr string
	}{
		{"1.2.3", 1, 2, 3, "1.2.3"},
		{"v1.2.3", 1, 2, 3, "1.2.3"},
		{"0.0.1", 0, 0, 1, "0.0.1"},
		{"6.10.0", 6, 10, 0, "6.10.0"},
		{"10.0.0", 10, 0, 0, "10.0.0"},
	}
	for _, tc := range valid {
		v, ok := updatecheck.ParseVersion(tc.in)
		if !ok {
			t.Errorf("ParseVersion(%q) = !ok, want ok", tc.in)
			continue
		}
		if v.Major != tc.major || v.Minor != tc.minor || v.Patch != tc.patch {
			t.Errorf("ParseVersion(%q) = %+v, want %d.%d.%d", tc.in, v, tc.major, tc.minor, tc.patch)
		}
		if v.String() != tc.normStr {
			t.Errorf("ParseVersion(%q).String() = %q, want %q", tc.in, v.String(), tc.normStr)
		}
		if !updatecheck.IsReleaseVersion(tc.in) {
			t.Errorf("IsReleaseVersion(%q) = false, want true", tc.in)
		}
	}

	invalid := []string{
		"", "dev", "v", "1.2", "1.2.3.4",
		"v7.2.0-3-gabcdef", "7.2.0-rc1", "7.2.0+build",
		"-1.0.0", "1.-2.0", "1.2.-3", "01.2.3", "1.02.3", "1.2.03",
		" 1.2.3", "1.2.3 ", "vv1.2.3",
	}
	for _, in := range invalid {
		if _, ok := updatecheck.ParseVersion(in); ok {
			t.Errorf("ParseVersion(%q) = ok, want !ok", in)
		}
		if updatecheck.IsReleaseVersion(in) {
			t.Errorf("IsReleaseVersion(%q) = true, want false", in)
		}
	}
}

func TestVersionOrderingMultiDigit(t *testing.T) {
	cases := []struct {
		a, b string
		want bool // a > b
	}{
		{"6.10.0", "6.9.0", true},
		{"10.0.0", "9.9.9", true},
		{"7.2.1", "7.2.0", true},
		{"7.2.0", "7.2.0", false},
		{"6.9.0", "6.10.0", false},
		{"7.1.9", "7.2.0", false},
	}
	for _, tc := range cases {
		a, okA := updatecheck.ParseVersion(tc.a)
		b, okB := updatecheck.ParseVersion(tc.b)
		if !okA || !okB {
			t.Fatalf("failed to parse %q or %q", tc.a, tc.b)
		}
		if got := a.GreaterThan(b); got != tc.want {
			t.Errorf("%s.GreaterThan(%s) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckNewerSameOlderAndHeaders(t *testing.T) {
	var (
		mu       sync.Mutex
		payload  map[string]any
		gotUA    string
		gotAccep string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotUA = r.Header.Get("User-Agent")
		gotAccep = r.Header.Get("Accept")
		body := payload
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	c := updatecheck.New("7.2.0", updatecheck.WithEndpoint(srv.URL), updatecheck.WithClient(srv.Client()))

	// Newer release is cached.
	mu.Lock()
	payload = map[string]any{
		"tag_name":   "v7.3.0",
		"html_url":   "https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0",
		"draft":      false,
		"prerelease": false,
	}
	mu.Unlock()

	if err := c.Check(context.Background()); err != nil {
		t.Fatalf("Check newer: %v", err)
	}
	if gotUA != "on-suite/7.2.0" {
		t.Errorf("User-Agent = %q, want on-suite/7.2.0", gotUA)
	}
	if gotAccep != "application/vnd.github+json" {
		t.Errorf("Accept = %q, want application/vnd.github+json", gotAccep)
	}
	rel, ok := c.Latest()
	if !ok || rel.Version != "7.3.0" || rel.URL != "https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0" {
		t.Fatalf("Latest = (%+v, %v), want 7.3.0 release", rel, ok)
	}
	if !c.HasUpdate() {
		t.Error("HasUpdate = false, want true")
	}

	// Same or older release clears the cache.
	for _, tag := range []string{"v7.2.0", "v7.1.0"} {
		mu.Lock()
		payload["tag_name"] = tag
		mu.Unlock()
		if err := c.Check(context.Background()); err != nil {
			t.Fatalf("Check %s: %v", tag, err)
		}
		if c.HasUpdate() {
			t.Errorf("HasUpdate = true after %s, want false", tag)
		}
	}
}

func TestCheckErrorsPreserveCachedRelease(t *testing.T) {
	var (
		mu     sync.Mutex
		status int
		body   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s, b := status, body
		mu.Unlock()
		w.WriteHeader(s)
		_, _ = w.Write([]byte(b))
	}))
	defer srv.Close()

	c := updatecheck.New("7.2.0", updatecheck.WithEndpoint(srv.URL), updatecheck.WithClient(srv.Client()))

	// Seed a valid cached release first.
	mu.Lock()
	status = http.StatusOK
	body = `{"tag_name":"v7.3.0","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0","draft":false,"prerelease":false}`
	mu.Unlock()
	if err := c.Check(context.Background()); err != nil {
		t.Fatalf("initial Check: %v", err)
	}

	failures := []struct {
		name   string
		status int
		body   string
	}{
		{"rate limited 403", http.StatusForbidden, `{"message":"rate limit"}`},
		{"rate limited 429", http.StatusTooManyRequests, `{"message":"rate limit"}`},
		{"server error 500", http.StatusInternalServerError, `error`},
		{"malformed json", http.StatusOK, `{not json`},
		{"draft release", http.StatusOK, `{"tag_name":"v7.4.0","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.4.0","draft":true,"prerelease":false}`},
		{"prerelease", http.StatusOK, `{"tag_name":"v7.4.0","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.4.0","draft":false,"prerelease":true}`},
		{"http html_url", http.StatusOK, `{"tag_name":"v7.4.0","html_url":"http://github.com/iliafrenkel/on-suite/releases/tag/v7.4.0"}`},
		{"lookalike host", http.StatusOK, `{"tag_name":"v7.4.0","html_url":"https://github.com.evil.example/iliafrenkel/on-suite/releases/tag/v7.4.0"}`},
		{"non-default port", http.StatusOK, `{"tag_name":"v7.4.0","html_url":"https://github.com:8443/iliafrenkel/on-suite/releases/tag/v7.4.0"}`},
		{"bad tag_name", http.StatusOK, `{"tag_name":"not-a-version","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.4.0"}`},
		{"oversized body", http.StatusOK, `{"tag_name":"v7.4.0","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.4.0","pad":"` + strings.Repeat("a", 1<<20+10) + `"}`},
	}

	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			mu.Lock()
			status, body = tc.status, tc.body
			mu.Unlock()

			if err := c.Check(context.Background()); err == nil {
				t.Fatalf("Check(%s) = nil, want error", tc.name)
			}
			rel, ok := c.Latest()
			if !ok || rel.Version != "7.3.0" {
				t.Errorf("cached release after %s = (%+v, %v), want preserved 7.3.0", tc.name, rel, ok)
			}
		})
	}
}

func TestDevBuildMakesZeroRequests(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	for _, ver := range []string{"dev", "", "v7.2.0-3-gabcdef"} {
		c := updatecheck.New(ver, updatecheck.WithEndpoint(srv.URL), updatecheck.WithClient(srv.Client()))
		if err := c.Check(context.Background()); err != nil {
			t.Errorf("Check(%q) = %v, want nil", ver, err)
		}
		if c.HasUpdate() {
			t.Errorf("HasUpdate(%q) = true, want false", ver)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("non-release builds made %d HTTP requests, want 0", hits.Load())
	}
}

func TestConcurrentCheckAndRead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v7.3.0","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0"}`))
	}))
	defer srv.Close()

	c := updatecheck.New("7.2.0", updatecheck.WithEndpoint(srv.URL), updatecheck.WithClient(srv.Client()))
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = c.Check(context.Background())
		}()
		go func() {
			defer wg.Done()
			_ = c.HasUpdate()
			_, _ = c.Latest()
		}()
	}
	wg.Wait()
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/platform/updatecheck/... -v`
Expected: FAIL (package has no non-test Go files).

- [ ] **Step 3: Implement `internal/platform/updatecheck/updatecheck.go`**

```go
// Package updatecheck checks GitHub for a newer ON Suite release and caches
// the result in memory (spec 2026-12-04-update-check-design.md).
//
// It is a leaf package with no internal imports: cmd/onsuite wires it into
// the job registry, render.Options, and admin.Deps.
package updatecheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultEndpoint  = "https://api.github.com/repos/iliafrenkel/on-suite/releases/latest"
	defaultTimeout   = 10 * time.Second
	maxResponseBytes = 1 << 20 // 1 MiB
)

// Release describes a newer upstream ON Suite release.
type Release struct {
	Version string // normalized X.Y.Z without leading "v"
	URL     string // https://github.com/... release page
}

// Version is a strict X.Y.Z semantic version with no prerelease or build suffix.
type Version struct {
	Major int
	Minor int
	Patch int
}

// String formats v as "Major.Minor.Patch".
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// GreaterThan reports whether v is strictly newer than other.
func (v Version) GreaterThan(other Version) bool {
	if v.Major != other.Major {
		return v.Major > other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor > other.Minor
	}
	return v.Patch > other.Patch
}

// ParseVersion parses a strict X.Y.Z version (optional single leading "v").
// Dev strings, git-describe suffixes, leading zeros, and negative numbers all
// return false so non-release builds never check or produce false positives.
func ParseVersion(s string) (Version, bool) {
	s = strings.TrimPrefix(s, "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, false
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, ok := parseUintSegment(p)
		if !ok {
			return Version{}, false
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, true
}

func parseUintSegment(s string) (int, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// IsReleaseVersion reports whether s is a valid X.Y.Z release version.
func IsReleaseVersion(s string) bool {
	_, ok := ParseVersion(s)
	return ok
}

// Option customises a Checker, primarily for tests.
type Option func(*Checker)

// WithEndpoint overrides the GitHub latest-release API URL.
func WithEndpoint(endpoint string) Option {
	return func(c *Checker) { c.endpoint = endpoint }
}

// WithClient overrides the HTTP client used to fetch releases.
func WithClient(client *http.Client) Option {
	return func(c *Checker) { c.client = client }
}

// Checker polls GitHub for the latest ON Suite release and caches any release
// newer than the running version.
type Checker struct {
	current   Version
	isRelease bool
	endpoint  string
	client    *http.Client

	mu     sync.RWMutex
	latest Release
}

// New constructs a Checker for currentVersion. If currentVersion is not a
// valid X.Y.Z release version, Check is a no-op and makes no HTTP requests.
func New(currentVersion string, opts ...Option) *Checker {
	v, ok := ParseVersion(currentVersion)
	c := &Checker{
		current:   v,
		isRelease: ok,
		endpoint:  defaultEndpoint,
		client:    &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Check fetches the latest release from GitHub and updates the in-memory cache.
// Any network, status, or validation error returns an error and leaves the
// previously cached release intact.
func (c *Checker) Check(ctx context.Context) error {
	if !c.isRelease {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return fmt.Errorf("updatecheck: build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "on-suite/"+c.current.String())

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("updatecheck: fetch latest release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("updatecheck: github returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("updatecheck: read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("updatecheck: response exceeded %d bytes", maxResponseBytes)
	}

	var rel githubRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return fmt.Errorf("updatecheck: decode response: %w", err)
	}
	if rel.Draft || rel.Prerelease {
		return errors.New("updatecheck: release is a draft or prerelease")
	}
	if err := validateReleaseURL(rel.HTMLURL); err != nil {
		return err
	}
	latestVer, ok := ParseVersion(rel.TagName)
	if !ok {
		return fmt.Errorf("updatecheck: invalid release tag %q", rel.TagName)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if latestVer.GreaterThan(c.current) {
		c.latest = Release{Version: latestVer.String(), URL: rel.HTMLURL}
	} else {
		c.latest = Release{}
	}
	return nil
}

// validateReleaseURL pins html_url to https://github.com (exact host, no
// non-default port) so a spoofed or malformed payload cannot inject an
// arbitrary link onto /admin.
func validateReleaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") {
		return fmt.Errorf("updatecheck: invalid release URL %q", raw)
	}
	return nil
}

// Latest returns the cached newer release, or (zero, false) if up to date or
// unchecked.
func (c *Checker) Latest() (Release, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.latest.Version == "" {
		return Release{}, false
	}
	return c.latest, true
}

// HasUpdate reports whether a newer release is currently cached.
func (c *Checker) HasUpdate() bool {
	_, ok := c.Latest()
	return ok
}
```

- [ ] **Step 4: Pin `internal/platform/updatecheck` in `internal/arch/arch_test.go`**

In `internal/arch/arch_test.go`:
1. Add `"internal/platform/updatecheck": nil,` to `TestWebContentPackagesAreLeaves`'s `allowed` map (or add a dedicated `TestUpdateCheckIsALeaf` right next to it — adding `"internal/platform/updatecheck": nil` to `allowed` or a dedicated 7-line `TestUpdateCheckIsALeaf` both enforce zero internal imports; a dedicated `TestUpdateCheckIsALeaf` keeps the web-content test name honest):
```go
// TestUpdateCheckIsALeaf: updatecheck knows GitHub's release endpoint and
// semver comparison, nothing about users, pages, storage or the rest of the
// platform (spec 2026-12-04-update-check-design.md).
func TestUpdateCheckIsALeaf(t *testing.T) {
	imports := scan(t)
	if deps := imports.prod["internal/platform/updatecheck"]; len(deps) != 0 {
		t.Errorf("internal/platform/updatecheck imports %v; it must be a leaf", deps)
	}
}
```
2. Add `"internal/platform/updatecheck",` to `TestScanSeesTheRealTree`.

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/platform/updatecheck/... ./internal/arch/... -race -count=1 -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/platform/updatecheck/updatecheck.go internal/platform/updatecheck/updatecheck_test.go internal/arch/arch_test.go
git commit -m "feat(platform): add updatecheck leaf package for GitHub release checks"
```

---

### Task 3: Add admin sidebar update badge to `render`, `base.html`, and `app.css`

**Files:**
- Modify: `internal/platform/render/render.go:35-96,113-125,221-228`
- Modify: `internal/platform/render/render_test.go:685-705`
- Modify: `internal/ui/templates/base.html:49-53,127-137`
- Modify: `internal/ui/static/app.css:336-346,499-538,2264-2270`

**Interfaces:**
- Consumes: `render.Shell.IsAdmin`
- Produces:
  - `render.Shell.UpdateAvailable bool`
  - `render.Options.UpdateAvailable func() bool` (optional; called by `Renderer.Page` only when `p.Shell.IsAdmin` is true)

- [ ] **Step 1: Write the failing tests in `internal/platform/render/render_test.go`**

Append to `internal/platform/render/render_test.go`:

```go
func TestAdminSidebarUpdateBadge(t *testing.T) {
	called := false
	r, err := render.NewRenderer(render.Options{
		Layouts:         ui.Templates(),
		AssetURL:        func(name string) string { return "/static/" + name },
		CSRFFieldName:   "csrf_token",
		UpdateAvailable: func() bool { called = true; return true },
	})
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	// Non-admin must never see the badge or even invoke UpdateAvailable.
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "sam", IsAdmin: false},
	}); err != nil {
		t.Fatalf("Page (non-admin): %v", err)
	}
	if called {
		t.Error("UpdateAvailable was called for a non-admin")
	}
	if strings.Contains(rec.Body.String(), "update available") {
		t.Error("non-admin page rendered update badge")
	}

	// Logged-out visitor must never see the badge.
	rec = httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: false},
	}); err != nil {
		t.Fatalf("Page (logged out): %v", err)
	}
	if strings.Contains(rec.Body.String(), "update available") {
		t.Error("logged-out page rendered update badge")
	}

	// Admin sees the badge via Options.UpdateAvailable.
	rec = httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", IsAdmin: true},
	}); err != nil {
		t.Fatalf("Page (admin): %v", err)
	}
	if !called {
		t.Error("UpdateAvailable was not called for admin")
	}
	if !strings.Contains(rec.Body.String(), "update available") {
		t.Error("admin page missing update badge when UpdateAvailable is true")
	}

	// Admin does not see the badge when UpdateAvailable returns false.
	rOff, err := render.NewRenderer(render.Options{
		Layouts:         ui.Templates(),
		AssetURL:        func(name string) string { return "/static/" + name },
		CSRFFieldName:   "csrf_token",
		UpdateAvailable: func() bool { return false },
	})
	if err != nil {
		t.Fatalf("NewRenderer (off): %v", err)
	}
	rec = httptest.NewRecorder()
	if err := rOff.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", IsAdmin: true},
	}); err != nil {
		t.Fatalf("Page (admin, no update): %v", err)
	}
	if strings.Contains(rec.Body.String(), "update available") {
		t.Error("admin page rendered update badge when UpdateAvailable is false")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/platform/render/... -run TestAdminSidebarUpdateBadge -v`
Expected: FAIL (`unknown field UpdateAvailable in struct literal of type render.Options`).

- [ ] **Step 3: Implement `render`, `base.html`, and `app.css` changes**

1. In `internal/platform/render/render.go`:
   - Add `UpdateAvailable bool` to `Shell` with doc comment:
     ```go
     // UpdateAvailable is true for admins when a newer ON Suite release is
     // cached by the update checker (spec 2026-12-04-update-check-design.md).
     UpdateAvailable bool
     ```
   - Add `UpdateAvailable func() bool` to `Options` with doc comment:
     ```go
     // UpdateAvailable, if set, reports whether a newer ON Suite release is
     // available. Injected so render never imports updatecheck; Page calls it
     // only when Shell.IsAdmin is true.
     UpdateAvailable func() bool
     ```
   - Add `updateAvailable func() bool` field to `Renderer`, assigned from `opts.UpdateAvailable` in `NewRenderer`.
   - In `Renderer.Page`:
     ```go
     if p.Shell.LoggedIn && p.Shell.IsAdmin && !p.Shell.UpdateAvailable && r.updateAvailable != nil {
         p.Shell.UpdateAvailable = r.updateAvailable()
     }
     ```
2. In `internal/ui/templates/base.html`:
   - Inside the `{{if .Shell.IsAdmin}}` block on the Admin sidebar link (line 135):
     ```html
     <a class="sidebar-item {{appColor "admin"}}" href="/admin/"{{if eq "admin" $.Shell.ActiveApp}} aria-current="page"{{end}}>{{icon "admin"}}<span class="sidebar-label">Admin</span>{{if .Shell.UpdateAvailable}}<span class="whats-new-dot"><span class="visually-hidden"> (update available)</span></span>{{end}}</a>
     ```
3. In `internal/ui/static/app.css`:
   - Add `position: relative;` to `.sidebar-item`.
   - Near `.shell-menu-item .whats-new-dot { margin-left: auto; }`, add:
     ```css
     .sidebar-item .whats-new-dot { margin-left: auto; }
     .app-sidebar[data-collapsed] .sidebar-item .whats-new-dot {
     	position: absolute;
     	top: 0.45rem;
     	right: 0.7rem;
     	margin-left: 0;
     }
     ```
   - Inside the `@media (max-width: 640px)` block (right next to `.app-sidebar[data-collapsed] .sidebar-label { display: inline; }`), reset the collapsed dot positioning for the phone drawer:
     ```css
     .app-sidebar[data-collapsed] .sidebar-item .whats-new-dot {
     	position: static;
     	margin-left: auto;
     }
     ```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/platform/render/... -race -count=1 -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/platform/render/render.go internal/platform/render/render_test.go internal/ui/templates/base.html internal/ui/static/app.css
git commit -m "feat(platform): show admin sidebar badge when a newer release is available"
```

---

### Task 4: Show update notice on `/admin`

**Files:**
- Modify: `internal/platform/admin/admin.go:29-108`
- Modify: `internal/platform/admin/admin_test.go:740-753`
- Modify: `internal/ui/templates/admin.html:1-15`

**Interfaces:**
- Consumes: nothing from `updatecheck` directly (uses injected func)
- Produces:
  - `admin.Deps.LatestRelease func() (version, url string, ok bool)`
  - `admin.UpdateInfo{Version, URL string}`
  - `admin.Report.Update UpdateInfo`

- [ ] **Step 1: Write the failing test in `internal/platform/admin/admin_test.go`**

Append to `internal/platform/admin/admin_test.go`:

```go
func TestTheAdminPageShowsAnUpdateNoticeWhenANewerReleaseIsAvailable(t *testing.T) {
	s := newServer(t)

	// When LatestRelease reports a newer release, the notice and link render.
	rec := httptest.NewRecorder()
	admin.Handler(admin.Deps{
		Config:  s.cfg,
		Render:  s.rend,
		Errors:  s.errs,
		Version: "7.2.0",
		Started: time.Now(),
		LatestRelease: func() (string, string, bool) {
			return "7.3.0", "https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0", true
		},
	}).ServeHTTP(rec, httptest.NewRequest("GET", "/admin/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	if !strings.Contains(doc.Text(), "ON Suite 7.3.0 is available.") {
		t.Errorf("page text missing update notice: %q", doc.Text())
	}
	doc.MustHave(`a[href="https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0"][target="_blank"][rel="noopener noreferrer"]`)

	// When LatestRelease is nil or returns ok=false, no update notice renders.
	for _, fn := range []func() (string, string, bool){
		nil,
		func() (string, string, bool) { return "", "", false },
	} {
		rec = httptest.NewRecorder()
		admin.Handler(admin.Deps{
			Config:        s.cfg,
			Render:        s.rend,
			Errors:        s.errs,
			Version:       "7.2.0",
			Started:       time.Now(),
			LatestRelease: fn,
		}).ServeHTTP(rec, httptest.NewRequest("GET", "/admin/", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "is available.") {
			t.Error("update notice rendered when no newer release is available")
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/platform/admin/... -run TestTheAdminPageShowsAnUpdateNoticeWhenANewerReleaseIsAvailable -v`
Expected: FAIL (`unknown field LatestRelease in struct literal of type admin.Deps`).

- [ ] **Step 3: Implement `admin.go` and `admin.html` changes**

1. In `internal/platform/admin/admin.go`:
   - Add to `Deps`:
     ```go
     // LatestRelease, if set, returns the cached newer upstream release
     // (version without leading "v", GitHub release-notes URL, and ok=true).
     LatestRelease func() (version, url string, ok bool)
     ```
   - Add type:
     ```go
     // UpdateInfo describes a newer upstream release shown in the admin banner.
     type UpdateInfo struct {
         Version string
         URL     string
     }
     ```
   - Add `Update UpdateInfo` to `Report`.
   - In `Deps.collect`:
     ```go
     if d.LatestRelease != nil {
         if ver, url, ok := d.LatestRelease(); ok {
             rep.Update = UpdateInfo{Version: ver, URL: url}
         }
     }
     ```
2. In `internal/ui/templates/admin.html`, directly after `<p class="faint">A read-only view of this server. Reload for current numbers.</p>` and before `<nav class="admin-nav" ...>`:
   ```html
   	{{if .Data.Update.Version}}
   	<p class="notice">ON Suite {{.Data.Update.Version}} is available. <a href="{{.Data.Update.URL}}" target="_blank" rel="noopener noreferrer">Release notes →</a></p>
   	{{end}}
   ```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/platform/admin/... -race -count=1 -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/platform/admin/admin.go internal/platform/admin/admin_test.go internal/ui/templates/admin.html
git commit -m "feat(platform): show newer release notice on /admin"
```

---

### Task 5: Register `"check for updates"` job and wire stack in `cmd/onsuite`

**Files:**
- Create: `cmd/onsuite/updatecheck.go`
- Create: `cmd/onsuite/updatecheck_test.go`
- Modify: `cmd/onsuite/serve.go:75-95`
- Modify: `cmd/onsuite/stack.go:13-50,70-78,142-158`

**Interfaces:**
- Consumes: `config.Config.CheckUpdates`, `updatecheck.New`, `updatecheck.IsReleaseVersion`, `updatecheck.Checker`, `render.Options.UpdateAvailable`, `admin.Deps.LatestRelease`
- Produces: `registerUpdateCheck(reg *jobs.Registry, cfg config.Config, version string, log *slog.Logger, opts ...updatecheck.Option) *updatecheck.Checker` and `stackDeps.UpdateChecker`

- [ ] **Step 1: Write the failing tests in `cmd/onsuite/updatecheck_test.go`**

```go
package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/auth"
	"github.com/iliafrenkel/on-suite/internal/platform/config"
	"github.com/iliafrenkel/on-suite/internal/platform/jobs"
	"github.com/iliafrenkel/on-suite/internal/platform/updatecheck"
)

func TestRegisterUpdateCheck(t *testing.T) {
	t.Run("registers on release version when enabled", func(t *testing.T) {
		reg := jobs.NewRegistry()
		cfg := config.Config{CheckUpdates: true}
		c := registerUpdateCheck(reg, cfg, "7.2.0", slog.New(slog.DiscardHandler))
		if c == nil {
			t.Fatal("registerUpdateCheck returned nil, want non-nil Checker")
		}
		snaps := reg.Snapshot()
		if len(snaps) != 1 {
			t.Fatalf("registered %d jobs, want 1", len(snaps))
		}
		if snaps[0].Name != "check for updates" || !snaps[0].Enabled || snaps[0].Interval != 24*time.Hour {
			t.Errorf("job = %+v, want enabled 24h 'check for updates'", snaps[0])
		}
	})

	t.Run("still registers when backup-interval is 0", func(t *testing.T) {
		reg := jobs.NewRegistry()
		cfg, err := config.Parse([]string{"-backup-interval", "0"}, nil, io.Discard)
		if err != nil {
			t.Fatalf("config.Parse: %v", err)
		}
		c := registerUpdateCheck(reg, cfg, "7.2.0", slog.New(slog.DiscardHandler))
		if c == nil {
			t.Fatal("registerUpdateCheck returned nil with --backup-interval 0")
		}
		if len(reg.Snapshot()) != 1 {
			t.Fatalf("registered %d jobs, want 1", len(reg.Snapshot()))
		}
	})

	t.Run("omitted when disabled", func(t *testing.T) {
		reg := jobs.NewRegistry()
		cfg := config.Config{CheckUpdates: false}
		if c := registerUpdateCheck(reg, cfg, "7.2.0", slog.New(slog.DiscardHandler)); c != nil {
			t.Fatal("registerUpdateCheck returned non-nil when CheckUpdates=false")
		}
		if len(reg.Snapshot()) != 0 {
			t.Errorf("registered %d jobs, want 0", len(reg.Snapshot()))
		}
	})

	t.Run("omitted on dev and non-release builds", func(t *testing.T) {
		for _, ver := range []string{"dev", "", "v7.2.0-3-gabcdef"} {
			reg := jobs.NewRegistry()
			cfg := config.Config{CheckUpdates: true}
			if c := registerUpdateCheck(reg, cfg, ver, slog.New(slog.DiscardHandler)); c != nil {
				t.Errorf("version %q: returned non-nil Checker", ver)
			}
			if len(reg.Snapshot()) != 0 {
				t.Errorf("version %q: registered %d jobs, want 0", ver, len(reg.Snapshot()))
			}
		}
	})

	t.Run("job returns error on failure so /admin/jobs records it", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer srv.Close()

		reg := jobs.NewRegistry()
		cfg := config.Config{CheckUpdates: true}
		registerUpdateCheck(reg, cfg, "7.2.0", slog.New(slog.DiscardHandler),
			updatecheck.WithEndpoint(srv.URL), updatecheck.WithClient(srv.Client()))

		if err := reg.Trigger("check-for-updates"); err != nil {
			t.Fatalf("Trigger: %v", err)
		}
		reg.Wait()

		snaps := reg.Snapshot()
		if len(snaps) != 1 || snaps[0].LastErr == "" {
			t.Errorf("job snapshot = %+v, want non-empty LastErr after HTTP 403", snaps)
		}
	})
}

func TestBuildStackWiresUpdateCheckerToAdminAndSidebar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v7.3.0","html_url":"https://github.com/iliafrenkel/on-suite/releases/tag/v7.3.0"}`))
	}))
	defer srv.Close()

	checker := updatecheck.New("7.2.0", updatecheck.WithEndpoint(srv.URL), updatecheck.WithClient(srv.Client()))
	if err := checker.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}

	cfg := config.Config{DataDir: t.TempDir()}
	handle, registry, _, err := openDatabase(context.Background(), cfg)
	if err != nil {
		t.Fatalf("openDatabase: %v", err)
	}
	defer func() { _ = handle.Close() }()

	users := auth.NewStore(handle)
	if _, err := users.CreateUser(context.Background(), "admin", "correct-horse-battery", true); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	stack, err := buildStack(stackDeps{
		DB:            handle,
		Users:         users,
		Registry:      registry,
		Jobs:          jobs.NewRegistry(),
		Log:           slog.New(slog.DiscardHandler),
		Version:       "7.2.0",
		UpdateChecker: checker,
	})
	if err != nil {
		t.Fatalf("buildStack: %v", err)
	}

	// Sign in as admin.
	loginGet := httptest.NewRecorder()
	stack.ServeHTTP(loginGet, httptest.NewRequest("GET", "/login", nil))
	var csrfCookie *http.Cookie
	for _, c := range loginGet.Result().Cookies() {
		if c.Name == "onsuite_csrf" {
			csrfCookie = c
		}
	}
	if csrfCookie == nil {
		t.Fatal("missing CSRF cookie on GET /login")
	}

	form := "username=admin&password=correct-horse-battery&csrf_token=" + csrfCookie.Value
	loginPost := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(csrfCookie)
	stack.ServeHTTP(loginPost, req)
	cookies := loginPost.Result().Cookies()

	adminRec := httptest.NewRecorder()
	adminReq := httptest.NewRequest("GET", "/admin/", nil)
	for _, c := range cookies {
		adminReq.AddCookie(c)
	}
	stack.ServeHTTP(adminRec, adminReq)

	if adminRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/ = %d, want 200", adminRec.Code)
	}
	body := adminRec.Body.String()
	if !strings.Contains(body, "ON Suite 7.3.0 is available.") {
		t.Error("/admin/ missing update notice")
	}
	if !strings.Contains(body, "update available") {
		t.Error("/admin/ missing sidebar update badge")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/onsuite/... -run "TestRegisterUpdateCheck|TestBuildStackWiresUpdateCheckerToAdminAndSidebar" -v`
Expected: FAIL (`undefined: registerUpdateCheck`, `unknown field UpdateChecker`).

- [ ] **Step 3: Create `cmd/onsuite/updatecheck.go` and wire `serve.go` + `stack.go`**

1. Create `cmd/onsuite/updatecheck.go`:
```go
package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/config"
	"github.com/iliafrenkel/on-suite/internal/platform/jobs"
	"github.com/iliafrenkel/on-suite/internal/platform/updatecheck"
)

const updateCheckInterval = 24 * time.Hour

// registerUpdateCheck constructs the GitHub release checker and registers its
// daily job when enabled on a release build (spec
// 2026-12-04-update-check-design.md).
//
// It lives outside registerMaintenance because maintenance jobs share
// cfg.BackupInterval and are all disabled by --backup-interval 0, whereas
// update checks have their own -check-updates flag.
func registerUpdateCheck(
	reg *jobs.Registry,
	cfg config.Config,
	ver string,
	log *slog.Logger,
	opts ...updatecheck.Option,
) *updatecheck.Checker {
	if !cfg.CheckUpdates || !updatecheck.IsReleaseVersion(ver) {
		return nil
	}
	checker := updatecheck.New(ver, opts...)
	reg.Register(
		"check for updates",
		"Checks GitHub for a newer ON Suite release and caches the result in memory.",
		updateCheckInterval,
		func(ctx context.Context) error {
			if err := checker.Check(ctx); err != nil {
				log.Warn("update check failed", "error", err)
				return err
			}
			return nil
		},
	)
	return checker
}
```
2. In `cmd/onsuite/serve.go`:
   - Right after `registerMaintenance(...)`, call:
     ```go
     updateChecker := registerUpdateCheck(maintenance, cfg, version, log)
     ```
   - Pass `UpdateChecker: updateChecker,` into `buildStack(stackDeps{...})`.
3. In `cmd/onsuite/stack.go`:
   - Import `"github.com/iliafrenkel/on-suite/internal/platform/updatecheck"`.
   - Add `UpdateChecker *updatecheck.Checker` to `stackDeps`.
   - When building `render.Options`:
     ```go
     var updateAvailable func() bool
     if deps.UpdateChecker != nil {
         updateAvailable = deps.UpdateChecker.HasUpdate
     }
     rend, err := render.NewRenderer(render.Options{
         Layouts:         ui.Templates(),
         AssetURL:        assets.URL,
         CSRFFieldName:   web.CSRFFormField,
         UpdateAvailable: updateAvailable,
     })
     ```
   - When building `admin.Deps`:
     ```go
     var latestRelease func() (string, string, bool)
     if deps.UpdateChecker != nil {
         latestRelease = func() (string, string, bool) {
             rel, ok := deps.UpdateChecker.Latest()
             return rel.Version, rel.URL, ok
         }
     }
     ```
     and set `LatestRelease: latestRelease,`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/onsuite/... -race -count=1 -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/onsuite/updatecheck.go cmd/onsuite/updatecheck_test.go cmd/onsuite/serve.go cmd/onsuite/stack.go
git commit -m "feat(platform): wire update check job and admin notifications in cmd/onsuite"
```

---

### Task 6: Update self-hosting and admin documentation + full CI check

**Files:**
- Modify: `docs/self-hosting/deploying.md`
- Modify: `docs/user/admin.md`

**Interfaces:**
- Consumes: flag `-check-updates` / `ONSUITE_CHECK_UPDATES`, job name `check for updates`
- Produces: updated self-hosting and in-app help docs (plain Markdown, no raw HTML, no `../` links in `docs/user/admin.md`)

- [ ] **Step 1: Add **Update checks** section to `docs/self-hosting/deploying.md`**

Right before `## Upgrades` in `docs/self-hosting/deploying.md`, add:

```markdown
## Update checks

Release builds contact GitHub (`api.github.com/repos/iliafrenkel/on-suite/releases/latest`)
once a day to check whether a newer ON Suite release is available. When one is,
administrators see a quiet dot on **Admin** in the sidebar and a note on
`/admin/` linking to its release notes. Nothing about your server or its users
is sent beyond the standard HTTPS request with `User-Agent: on-suite/<version>`.

Only builds whose version is a plain `X.Y.Z` (optionally `v`-prefixed) check:
`dev` builds, and self-built binaries whose `git describe` version is not
exactly on a tag (such as `v7.2.0-3-gabcdef`), never contact GitHub.

To turn update checks off completely, pass `--check-updates=false` or set
`ONSUITE_CHECK_UPDATES=false` and restart.
```

- [ ] **Step 2: Update `docs/user/admin.md`**

1. Under `## What the admin page shows` (at the top of the section, before the bullet list), add a short note:
   ```markdown
   When a newer ON Suite release is available on GitHub, **Admin** in the
   sidebar shows a small dot and a notice appears at the top of the admin page
   with a link to the release notes. Only admins see it; it clears once the
   server is upgraded. To turn this off, start ON Suite with
   `--check-updates=false` (`ONSUITE_CHECK_UPDATES=false`).
   ```
2. Under `The jobs are:` in `## Background jobs`, add:
   ```markdown
   - **check for updates** — once a day on release builds (unless turned off
     with `--check-updates=false`), checks GitHub for a newer ON Suite release
     and caches the result in memory.
   ```

- [ ] **Step 3: Run full CI check**

Run:
```bash
gofmt -l .
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go mod tidy
git diff --exit-code go.mod go.sum
go test ./... -race -count=1
```
Expected: `gofmt -l .` prints nothing; all other commands exit 0 with every test passing.

- [ ] **Step 4: Commit**

```bash
git add docs/self-hosting/deploying.md docs/user/admin.md
git commit -m "docs: document admin update checks in deploying and admin guides"
```
