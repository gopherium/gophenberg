// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/cron"
)

// autoDraftStore stands in for the content store, recording the time each cleanup names and answering a count.
type autoDraftStore struct {
	count   int
	err     error
	cutoffs []time.Time
}

// DeleteAutoDrafts records the time and answers the count and the error it holds.
func (s *autoDraftStore) DeleteAutoDrafts(_ context.Context, createdBefore time.Time) (int, error) {
	s.cutoffs = append(s.cutoffs, createdBefore)
	return s.count, s.err
}

// runAutoDraftCleanup runs the cleanup for a week over store at the time and returns the job, its log and its error.
func runAutoDraftCleanup(store *autoDraftStore, at time.Time) (cron.Job, string, error) {
	logs := &bytes.Buffer{}
	job := autoDraftCleanup(store, 24*time.Hour, 7*24*time.Hour, slog.New(slog.NewTextHandler(logs, nil)))
	err := job.Run(context.Background(), at)
	return job, logs.String(), err
}

func TestAutoDraftCleanupIsTheCoreJobEveryInterval(t *testing.T) {
	t.Parallel()

	job, _, _ := runAutoDraftCleanup(&autoDraftStore{}, time.Now())
	if job.Name != "core/auto-draft-cleanup" || job.Every != 24*time.Hour {
		t.Errorf("the cleanup job is %q every %s, want core/auto-draft-cleanup every day", job.Name, job.Every)
	}
}

func TestAutoDraftCleanupDeletesWhatIsOlderThanTheAge(t *testing.T) {
	t.Parallel()

	store := &autoDraftStore{}
	if _, _, err := runAutoDraftCleanup(store, time.Date(2026, time.October, 13, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("the cleanup failed: %v", err)
	}
	want := time.Date(2026, time.October, 6, 10, 0, 0, 0, time.UTC)
	if len(store.cutoffs) != 1 || !store.cutoffs[0].Equal(want) {
		t.Errorf("the cleanup named %v, want one delete before %s", store.cutoffs, want)
	}
}

func TestAutoDraftCleanupLogsHowManyItDeleted(t *testing.T) {
	t.Parallel()

	if _, logText, _ := runAutoDraftCleanup(&autoDraftStore{count: 3}, time.Now()); !strings.Contains(
		logText, `msg="deleted old auto-drafts" count=3`) {
		t.Errorf("the cleanup logged %q, want the three deleted ones", logText)
	}
	if _, logText, _ := runAutoDraftCleanup(&autoDraftStore{}, time.Now()); logText != "" {
		t.Errorf("the cleanup logged %q, want nothing when it deleted none", logText)
	}
}

func TestAutoDraftCleanupReportsAStoreItCannotReach(t *testing.T) {
	t.Parallel()

	errUnreachable := errors.New("the store is unreachable")
	if _, logText, err := runAutoDraftCleanup(&autoDraftStore{err: errUnreachable}, time.Now()); !errors.Is(
		err, errUnreachable) || logText != "" {
		t.Errorf("the cleanup error = %v with the log %q, want %v and no log", err, logText, errUnreachable)
	}
}
