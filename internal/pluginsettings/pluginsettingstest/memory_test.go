// SPDX-License-Identifier: Apache-2.0

package pluginsettingstest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// errUnreachable is the failure every broken store and hook answers.
var errUnreachable = errors.New("the database is unreachable")

// recorder is a testing.TB that keeps each failure it is told about and goes on.
type recorder struct {
	testing.TB
	failures []string
}

// Helper marks nothing.
func (r *recorder) Helper() {}

// Errorf keeps the failure.
func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

// Fatalf keeps the failure and returns, where a real test would stop.
func (r *recorder) Fatalf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

// brokenStore is a plugin settings store whose every read and change fails.
type brokenStore struct{}

// Saved answers the store's failure.
func (brokenStore) Saved(context.Context) (map[string]map[string]string, error) {
	return nil, errUnreachable
}

// Change answers the store's failure.
func (brokenStore) Change(context.Context, string, func(map[string]string) (map[string]string, error)) error {
	return errUnreachable
}

// memoryStores returns a fresh memory store and its own way to add a plugin record.
func memoryStores(*testing.T) Stores {
	store := NewMemoryStore()
	return Stores{Store: store, AddRecord: store.AddRecord}
}

func TestMemoryStoreRunsTheSharedSuite(t *testing.T) {
	t.Parallel()

	Run(t, memoryStores)
}

func TestAddingARecordAgainKeepsItsSavedValues(t *testing.T) {
	t.Parallel()
	s := memoryStores(t)
	mustAdd(t, s, "notes")
	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes"}))

	mustAdd(t, s, "notes")

	wantSaved(t, s, byPlugin{"notes": {"title": "Field Notes"}})
}

func TestHelpersReportWhatAStoreGotWrong(t *testing.T) {
	t.Parallel()
	broken := Stores{Store: brokenStore{}, AddRecord: func(context.Context, string) error { return errUnreachable }}
	tests := map[string]struct {
		check func(t testing.TB)
		want  []string
	}{
		"a record the hook could not add": {
			check: func(t testing.TB) { mustAdd(t, broken, "notes") },
			want:  []string{"adding the plugin record notes: the database is unreachable"},
		},
		"a change the store could not save": {
			check: func(t testing.TB) { mustChange(t, broken, "notes", answering(nil)) },
			want:  []string{"Change(notes) error = the database is unreachable"},
		},
		"a read the store could not answer": {
			check: func(t testing.TB) { mustRead(t, broken) },
			want:  []string{"Saved() error = the database is unreachable"},
		},
		"a nil map where an empty one is wanted": {
			check: func(t testing.TB) { wantEqual(t, "Saved()", byPlugin(nil), byPlugin{}) },
			want:  []string{"Saved() = map[string]map[string]string(nil), want map[string]map[string]string{}"},
		},
		"values that differ": {
			check: func(t testing.TB) {
				wantEqual(t, "held", map[string]string{"title": "Field Notes"}, map[string]string{"title": "Trail Log"})
			},
			want: []string{`held = map[string]string{"title":"Field Notes"}, want map[string]string{"title":"Trail Log"}`},
		},
		"an error from change that comes back wrapped": {
			check: func(t testing.TB) { wantSame(t, fmt.Errorf("saving: %w", errUnreachable), errUnreachable) },
			want: []string{
				"Change() error = saving: the database is unreachable, want the database is unreachable as change answered it",
			},
		},
		"an error that is not ErrNoRecord": {
			check: func(t testing.TB) { wantNoRecord(t, errUnreachable) },
			want:  []string{"Change() error = the database is unreachable, want ErrNoRecord"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := &recorder{TB: t}

			tt.check(r)

			if !slices.Equal(r.failures, tt.want) {
				t.Errorf("failures = %q, want %q", r.failures, tt.want)
			}
		})
	}
}
