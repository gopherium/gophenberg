// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"io/fs"
	"testing"
)

// deletedEntry is an entry of a folder that was deleted after the folder was listed.
type deletedEntry struct {
	fs.DirEntry
}

// Info fails with fs.ErrNotExist.
func (deletedEntry) Info() (fs.FileInfo, error) {
	return nil, fs.ErrNotExist
}

func TestModTimeOfIsTheZeroTimeForAnEntryDeletedSinceItWasListed(t *testing.T) {
	t.Parallel()

	if modTime := modTimeOf(deletedEntry{}); !modTime.IsZero() {
		t.Errorf("modTimeOf() of a deleted entry = %v, want the zero time", modTime)
	}
}

func TestLoopbackReachesAListenerOnEveryInterfaceFromThisHost(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]string{
		"0.0.0.0:8081":   "127.0.0.1:8081",
		"[::]:8081":      "[::1]:8081",
		"127.0.0.1:8081": "127.0.0.1:8081",
		"[::1]:8081":     "[::1]:8081",
		"10.0.0.7:8081":  "10.0.0.7:8081",
	} {
		if got := loopback(address); got != want {
			t.Errorf("loopback(%q) = %q, want %q", address, got, want)
		}
	}
}
