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
