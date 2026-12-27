// SPDX-License-Identifier: Apache-2.0

package app

import (
	"reflect"
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

func TestSiteUpdatesOverviewDropsTheFailureOfAnUpdateTheRunningVersionReached(t *testing.T) {
	t.Parallel()

	failure := &updater.JobFailure{From: "0.20.0", To: "0.20.1", Step: updater.StepDownload}
	jobWithFailure := &updater.LastUpdate{Step: updater.StepCommitted, From: "0.19.0", To: "0.20.0", Failure: failure}
	jobWithoutFailure := &updater.LastUpdate{Step: updater.StepCommitted, From: "0.19.0", To: "0.20.0"}
	jobWithLinkedBuildFailure := &updater.LastUpdate{Failure: &updater.JobFailure{
		From: "0.20.0", To: "0.20.1-plugins-3fa9c1d2e4b7", Step: updater.StepDownload,
	}}
	for name, tc := range map[string]struct {
		job            *updater.LastUpdate
		runningVersion string
		want           *updater.LastUpdate
	}{
		"a failure of an update to a newer version": {
			job: jobWithFailure, runningVersion: "0.20.0", want: jobWithFailure,
		},
		"a failure of an update to the running version": {
			job: jobWithFailure, runningVersion: "0.20.1", want: jobWithoutFailure,
		},
		"a failure alone, to the running version": {
			job: &updater.LastUpdate{Failure: failure}, runningVersion: "0.20.1",
		},
		"a failure of a build linked with plugins, on an earlier candidate": {
			job: jobWithLinkedBuildFailure, runningVersion: "0.20.1-rc.1", want: jobWithLinkedBuildFailure,
		},
		"no update at all": {runningVersion: "0.20.1"},
	} {
		got := withoutReachedFailure(updater.Overview{Job: tc.job}, tc.runningVersion)

		if !reflect.DeepEqual(got.Job, tc.want) {
			t.Errorf("withoutReachedFailure() with %s = %+v, want %+v", name, got.Job, tc.want)
		}
	}
}

func TestSiteUpdatesOverviewListsTheRunningVersionAsRefusedOnlyWhileTheUpdateToItStaysFailed(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		state updater.State
		want  []string
	}{
		"no update": {want: []string{"0.19.5"}},
		"a job that stopped before its switch": {
			state: updater.State{Step: updater.StepBackup, From: version.Version(), To: "99.0.0"}, want: []string{"0.19.5"},
		},
		"an update to another version that stays failed": {
			state: updater.State{Step: updater.StepFailed, From: version.Version(), To: "99.0.0", LongJump: true},
			want:  []string{"0.19.5"},
		},
		"an update to it that stays failed": {
			state: updater.State{Step: updater.StepFailed, From: "0.19.0", To: version.Version(), LongJump: true},
			want:  []string{"0.19.5", version.Version()},
		},
	} {
		updates := officialUpdates(t)
		tc.state.Refused = []string{"0.19.5", version.Version()}
		if err := (updater.Layout{Root: updates.install.Root}).WriteState(tc.state); err != nil {
			t.Fatalf("writing the update state: %v", err)
		}

		overview, err := updates.Overview(t.Context())

		if err != nil || !slices.Equal(overview.Refused, tc.want) {
			t.Errorf("Overview() on %s after %s lists %q as refused, %v, want %q", version.Version(), name,
				overview.Refused, err, tc.want)
		}
	}
}
