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

	"github.com/iliafrenkel/on-suite/internal/apptest"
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
	if _, err := users.CreateUser(context.Background(), "admin", apptest.PasswordHash, true); err != nil {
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

	form := "username=admin&password=" + apptest.Password + "&csrf_token=" + csrfCookie.Value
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
