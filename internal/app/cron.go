// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/gouncer/authkit"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/server"
)

// sessionCleanupJob names the core job that deletes expired sessions, account links and the accounts they leave.
const sessionCleanupJob = "core/session-cleanup"

// autoDraftCleanupJob names the core job that deletes the auto-drafts nobody saved.
const autoDraftCleanupJob = "core/auto-draft-cleanup"

// minSecretLength is the fewest characters a cron secret may hold.
const minSecretLength = 32

// cronSettings carries the settings of the cron jobs.
type cronSettings struct {
	secret                   string
	onVisits                 bool
	pace                     time.Duration
	timeLimit                time.Duration
	lease                    time.Duration
	stopGrace                time.Duration
	sessionCleanupInterval   time.Duration
	autoDraftCleanupInterval time.Duration
	autoDraftMaxAge          time.Duration
}

// cronSettingsFrom reads the cron job settings, refusing a short secret, a site no trigger reaches and a short lease.
func cronSettingsFrom(env gonsole.Env) (cronSettings, error) {
	var held cronSettings
	if err := cronTimingsFrom(env, &held); err != nil {
		return cronSettings{}, err
	}
	if err := cronTriggersFrom(env, &held); err != nil {
		return cronSettings{}, err
	}
	return held, nil
}

// cronTimingsFrom reads the durations of the cron jobs, each above zero, and rejects a lease not above the time limit.
func cronTimingsFrom(env gonsole.Env, settings *cronSettings) error {
	for _, timing := range []struct {
		name     string
		fallback time.Duration
		target   *time.Duration
	}{
		{"CRON_VISIT_PACE", time.Minute, &settings.pace},
		{"CRON_TIME_LIMIT", 30 * time.Second, &settings.timeLimit},
		{"CRON_LEASE", time.Minute, &settings.lease},
		{"CRON_STOP_GRACE", 2 * time.Second, &settings.stopGrace},
		{"SESSION_CLEANUP_INTERVAL", time.Hour, &settings.sessionCleanupInterval},
		{"AUTO_DRAFT_CLEANUP_INTERVAL", 24 * time.Hour, &settings.autoDraftCleanupInterval},
		{"AUTO_DRAFT_MAX_AGE", 7 * 24 * time.Hour, &settings.autoDraftMaxAge},
	} {
		duration, err := env.Duration(timing.name, timing.fallback)
		if err != nil {
			return err
		}
		*timing.target = duration
	}
	if settings.lease <= settings.timeLimit {
		return fmt.Errorf("%s: must stand above %s, got %v",
			env.Key("CRON_LEASE"), env.Key("CRON_TIME_LIMIT"), settings.lease)
	}
	return nil
}

// cronTriggersFrom reads the cron secret and the visit switch, refusing a short secret by its length alone.
func cronTriggersFrom(env gonsole.Env, held *cronSettings) error {
	held.secret = env.Value("CRON_SECRET")
	if length := utf8.RuneCountInString(held.secret); held.secret != "" && length < minSecretLength {
		return fmt.Errorf("%s: must be at least %d characters, got %d",
			env.Key("CRON_SECRET"), minSecretLength, length)
	}
	onVisits, err := env.Flag("CRON_ON_VISITS", true)
	if err != nil {
		return err
	}
	if !onVisits && held.secret == "" {
		return fmt.Errorf("%s: must stay true while %s is empty, or no cron job ever runs",
			env.Key("CRON_ON_VISITS"), env.Key("CRON_SECRET"))
	}
	held.onVisits = onVisits
	return nil
}

// siteCron holds the site's cron runs and the grace they get to stop.
type siteCron struct {
	runs      *server.CronRuns
	stopGrace time.Duration
}

// cronOf returns the site's cron jobs over the cron store the site holds: the two cleanups, then the other jobs given.
func cronOf(settings cronSettings, siteStores site, logger *slog.Logger, otherJobs ...cron.Job) siteCron {
	runner := cron.New(cron.Config{
		Jobs: append([]cron.Job{
			sessionCleanup(siteStores.users, settings.sessionCleanupInterval, logger),
			autoDraftCleanup(siteStores.content, settings.autoDraftCleanupInterval, settings.autoDraftMaxAge, logger),
		}, otherJobs...),
		Store:     siteStores.cronStore,
		TimeLimit: settings.timeLimit,
		Lease:     settings.lease,
		Logger:    logger,
	})
	return siteCron{runs: server.NewCronRuns(runner, settings.pace, time.Now), stopGrace: settings.stopGrace}
}

// sessionCleanup returns the job that deletes expired sessions and account links at the time the runner hands it.
func sessionCleanup(store authkit.SessionReaper, interval time.Duration, logger *slog.Logger) cron.Job {
	return cron.Job{Name: sessionCleanupJob, Every: interval, Run: func(ctx context.Context, now time.Time) error {
		sessions, tokens, err := authkit.Sweep(ctx, store, now)
		logSessionCleanup(logger, sessions, tokens)
		return err
	}}
}

// logSessionCleanup logs how many sessions and tokens a cleanup removed in the reaper's words, quiet about none.
func logSessionCleanup(logger *slog.Logger, sessions, tokens int64) {
	if sessions > 0 {
		logger.Info("reaped expired sessions", "count", sessions)
	}
	if tokens > 0 {
		logger.Info("reaped expired tokens", "count", tokens)
	}
}

// autoDraftDeleter deletes the auto-drafts created before a time and returns how many.
type autoDraftDeleter interface {
	DeleteAutoDrafts(ctx context.Context, createdBefore time.Time) (int, error)
}

// autoDraftCleanup returns the job that deletes the auto-drafts older than maxAge at the time the runner hands it.
func autoDraftCleanup(store autoDraftDeleter, interval, maxAge time.Duration, logger *slog.Logger) cron.Job {
	return cron.Job{Name: autoDraftCleanupJob, Every: interval, Run: func(ctx context.Context, now time.Time) error {
		deleted, err := store.DeleteAutoDrafts(ctx, now.Add(-maxAge))
		if deleted > 0 {
			logger.Info("deleted old auto-drafts", "count", deleted)
		}
		return err
	}}
}

// serverOf returns the HTTP server for handler, cutting the cron runs as soon as it begins to shut down.
func (c siteCron) serverOf(settings runConfig, handler http.Handler) *http.Server {
	srv := httpServerFrom(settings, handler)
	srv.RegisterOnShutdown(c.runs.Cut)
	return srv
}

// stop returns the server's stop: the cron runs within their own grace, then the plugins within theirs.
func (c siteCron) stop(host *pluginkit.Host, grace time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.stopGrace)
		defer cancel()
		closed := c.runs.Close(closing)
		return errors.Join(closed, stopPlugins(ctx, host, grace))
	}
}
