// SPDX-License-Identifier: Apache-2.0

package cron_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/cron/crontest"
)

// settleRun takes a run of the job called name in store at start and settles it with outcome.
func settleRun(t *testing.T, store cron.Store, name string, outcome cron.Outcome) {
	t.Helper()
	lease, isTaken, err := store.Take(t.Context(), cron.Lease{
		Name: name, Token: "first", Taken: start, Until: start.Add(time.Minute),
	})
	if err != nil || !isTaken {
		t.Fatalf("Take(%s) = %v, %v, want the job taken", name, isTaken, err)
	}
	if err := store.Settle(t.Context(), lease, outcome); err != nil {
		t.Fatalf("Settle(%s) = %v, want nil", name, err)
	}
}

func TestNextRunNamesWhenAStoredJobFallsDue(t *testing.T) {
	t.Parallel()

	store := crontest.NewMemoryStore()
	settleRun(t, store, "tidy", cron.Outcome{NextRun: start.Add(time.Hour), Finished: start})

	nextRun, err := cron.NextRun(t.Context(), store, "tidy")

	if err != nil || !nextRun.Equal(start.Add(time.Hour)) {
		t.Errorf("NextRun() = %v, %v, want %v", nextRun, err, start.Add(time.Hour))
	}
}

func TestNextRunOfAJobTheStoreHoldsNoSlotOfIsTheZeroTime(t *testing.T) {
	t.Parallel()

	nextRun, err := cron.NextRun(t.Context(), crontest.NewMemoryStore(), "tidy")

	if err != nil || !nextRun.IsZero() {
		t.Errorf("NextRun() of a job never stored = %v, %v, want the zero time", nextRun, err)
	}
}

func TestNextRunReportsSlotsItCannotRead(t *testing.T) {
	t.Parallel()

	slotsErr := errors.New("the store is unreachable")

	_, err := cron.NextRun(t.Context(), &failingStore{Store: crontest.NewMemoryStore(), slotsErr: slotsErr}, "tidy")

	if !errors.Is(err, slotsErr) {
		t.Errorf("NextRun() over a store it cannot read = %v, want %v", err, slotsErr)
	}
}

func TestSlotOfNamesHowTheLastRunOfAStoredJobEnded(t *testing.T) {
	t.Parallel()

	store := crontest.NewMemoryStore()
	settleRun(t, store, "archive", cron.Outcome{NextRun: start.Add(time.Hour), Finished: start})
	settleRun(t, store, "tidy", cron.Outcome{
		NextRun: start.Add(2 * time.Hour), Finished: start.Add(time.Second), Failure: "the disk is full",
	})

	slot, err := cron.SlotOf(t.Context(), store, "tidy")

	want := cron.Slot{
		Name: "tidy", NextRun: start.Add(2 * time.Hour), LastRunFinishedAt: start.Add(time.Second),
		LastRunFailure: "the disk is full",
	}
	if err != nil || slot != want {
		t.Errorf("SlotOf() of a job whose last run failed = %+v, %v, want %+v", slot, err, want)
	}
}

func TestSlotOfAJobTheStoreHoldsNoSlotOfIsTheZeroSlot(t *testing.T) {
	t.Parallel()

	store := crontest.NewMemoryStore()
	settleRun(t, store, "archive", cron.Outcome{NextRun: start.Add(time.Hour), Finished: start})

	slot, err := cron.SlotOf(t.Context(), store, "tidy")

	if err != nil || slot != (cron.Slot{}) {
		t.Errorf("SlotOf() of a job never stored = %+v, %v, want the zero slot", slot, err)
	}
}

func TestSlotOfReportsSlotsItCannotRead(t *testing.T) {
	t.Parallel()

	slotsErr := errors.New("the store is unreachable")

	slot, err := cron.SlotOf(t.Context(), &failingStore{Store: crontest.NewMemoryStore(), slotsErr: slotsErr}, "tidy")

	if !errors.Is(err, slotsErr) || !strings.HasPrefix(err.Error(), "cron: read the slots: ") ||
		slot != (cron.Slot{}) {
		t.Errorf("SlotOf() over a store it cannot read = %+v, %v, want the zero slot and %v named as a read of the "+
			"slots", slot, err, slotsErr)
	}
}
