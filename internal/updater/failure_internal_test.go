// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"io/fs"
	"syscall"
	"testing"
)

func TestFailureCodeOfNamesAFullDiskBeforeTheCodeOfTheStep(t *testing.T) {
	t.Parallel()

	err := withFailureCode(FailureBackup, &fs.PathError{Op: "write", Path: "backups", Err: syscall.ENOSPC})

	if code := failureCodeOf(err); code != FailureDiskFull {
		t.Errorf("failureCodeOf(%v) = %q, want %q", err, code, FailureDiskFull)
	}
}
