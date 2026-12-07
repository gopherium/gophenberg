// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/testdb"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// errUpdateRunningCheck is the failure a check of whether an update runs answers with when it cannot read it.
var errUpdateRunningCheck = errors.New("update running check failure")

func TestSiteUpdatesOverviewSaysWhetherAnUpdateRunsNow(t *testing.T) {
	t.Parallel()

	updates := officialUpdates(t)
	admin := idleUpdates(t)
	updates.isUpdateRunning = updateRunningCheck(admin, nil)

	overviewWithNoUpdate, err := updates.Overview(t.Context())
	if err != nil || overviewWithNoUpdate.Updating {
		t.Errorf("Overview() with no update under way = %t, %v, want false", overviewWithNoUpdate.Updating, err)
	}
	if !admin.tryMarkUpdateRunning() {
		t.Fatal("tryMarkUpdateRunning() = false on a serve run with no update, want the update under way")
	}
	defer admin.markUpdateDone()

	overviewDuringUpdate, err := updates.Overview(t.Context())

	if err != nil || !overviewDuringUpdate.Updating {
		t.Errorf("Overview() while an update runs = %t, %v, want true", overviewDuringUpdate.Updating, err)
	}
}

func TestSiteUpdatesOverviewFailsWhenItCannotReadWhetherAnUpdateRuns(t *testing.T) {
	t.Parallel()

	updates := officialUpdates(t)
	updates.isUpdateRunning = func(context.Context) (bool, error) { return false, errUpdateRunningCheck }

	if _, err := updates.Overview(t.Context()); !errors.Is(err, errUpdateRunningCheck) {
		t.Errorf("Overview() over a check of a running update it cannot read = %v, want %v", err, errUpdateRunningCheck)
	}
}

// lookupCallbackSettings is a site setting store in memory that calls onFirstLookup on its first lookup.
type lookupCallbackSettings struct {
	heldSettings
	once          sync.Once
	onFirstLookup func()
}

// Lookup calls onFirstLookup on the first lookup, then returns the value stored under key.
func (s *lookupCallbackSettings) Lookup(ctx context.Context, key string) (string, bool, error) {
	s.once.Do(s.onFirstLookup)
	return s.heldSettings.Lookup(ctx, key)
}

func TestSiteUpdatesOverviewSaysAnUpdateRunsWhenItStartsOrEndsDuringTheReadOfTheJob(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		isRunningAtStart bool
		onFirstLookup    func(t *testing.T, admin *adminUpdates)
	}{
		"an update that ends": {isRunningAtStart: true, onFirstLookup: func(_ *testing.T, admin *adminUpdates) {
			admin.markUpdateDone()
		}},
		"an update that starts": {onFirstLookup: func(t *testing.T, admin *adminUpdates) {
			if !admin.tryMarkUpdateRunning() {
				t.Error("tryMarkUpdateRunning() = false on a serve run with no update, want the update under way")
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			updates := officialUpdates(t)
			admin := idleUpdates(t)
			updates.isUpdateRunning = updateRunningCheck(admin, nil)
			if test.isRunningAtStart && !admin.tryMarkUpdateRunning() {
				t.Fatal("tryMarkUpdateRunning() = false on a serve run with no update, want the update under way")
			}
			updates.store = &lookupCallbackSettings{
				heldSettings:  heldSettings{values: map[string]string{}},
				onFirstLookup: func() { test.onFirstLookup(t, admin) },
			}

			overview, err := updates.Overview(t.Context())

			if err != nil || !overview.Updating {
				t.Errorf("Overview() as %s during the read of the job = %t, %v, want true", name, overview.Updating, err)
			}
		})
	}
}

func TestSiteUpdatesOverviewReadsTheJobAgainWhenAnUpdateEndsBetweenTheJobAndTheSecondCheck(t *testing.T) {
	t.Parallel()

	updates := officialUpdates(t)
	layout := updates.install.Layout()
	stateAtDownload := updater.State{Step: updater.StepDownload, From: version.Version(), To: "99.0.0"}
	stateAfterFailure := updater.State{Failure: &updater.JobFailure{
		At: time.Now().UTC(), From: version.Version(), To: "99.0.0", Step: updater.StepDownload, Error: "a failed download",
	}}
	if err := layout.WriteState(stateAtDownload); err != nil {
		t.Fatalf("WriteState() = %v, want the job at its download", err)
	}
	checkCount := 0
	updates.isUpdateRunning = func(context.Context) (bool, error) {
		checkCount++
		if checkCount == 2 {
			return false, layout.WriteState(stateAfterFailure)
		}
		return false, nil
	}

	overview, err := updates.Overview(t.Context())

	if err != nil || overview.Job == nil || overview.Job.Failure == nil || overview.Job.Step == updater.StepDownload {
		t.Errorf("Overview() as the update fails between the job and the second check = %+v, %v, want its failure",
			overview.Job, err)
	}
}

func TestSiteUpdatesOverviewSaysAnUpdateRunsWhileAnotherProcessHoldsTheUpdateLock(t *testing.T) {
	t.Parallel()

	db := testdb.Open(t, emptyDatabaseURL(t))
	updates := officialUpdates(t)
	updates.isUpdateRunning = updateRunningCheck(idleUpdates(t), db)
	release, err := updater.Lock(t.Context(), db)
	if err != nil {
		t.Fatalf("Lock() = %v, want the update lock taken as update:apply takes it", err)
	}

	overviewWhileLocked, err := updates.Overview(t.Context())

	if err != nil || !overviewWhileLocked.Updating {
		t.Errorf("Overview() while update:apply holds the lock = %t, %v, want true", overviewWhileLocked.Updating, err)
	}
	release()
	if overviewAfterUnlock, err := updates.Overview(t.Context()); err != nil || overviewAfterUnlock.Updating {
		t.Errorf("Overview() once update:apply let go = %t, %v, want false", overviewAfterUnlock.Updating, err)
	}
}
