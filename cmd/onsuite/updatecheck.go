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
