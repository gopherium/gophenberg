// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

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
