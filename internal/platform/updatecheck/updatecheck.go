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
