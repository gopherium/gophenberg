// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"errors"
	"syscall"
)

// FailureCode names why a job failed, which the admin shows as a sentence in the language of the reader.
type FailureCode string

const (
	// FailureDiskFull is a disk with no room left for what a step writes.
	FailureDiskFull FailureCode = "update_disk_full"
	// FailureDownloadRefused is a site that answered the request for the archive with anything but the archive.
	FailureDownloadRefused FailureCode = "update_download_refused"
	// FailureDownloadStopped is a download that did not start or did not end.
	FailureDownloadStopped FailureCode = "update_download_stopped"
	// FailureChecksumMismatch is an archive whose checksum is not the one the release record names.
	FailureChecksumMismatch FailureCode = "update_checksum_mismatch"
	// FailureUnsigned is an archive that no key of the key list signed.
	FailureUnsigned FailureCode = "update_unsigned"
	// FailureArchiveRejected is an archive that is too large, cannot be read or holds what no release holds.
	FailureArchiveRejected FailureCode = "update_archive_rejected"
	// FailureBuildRejected is a build that does not run or says it is another one.
	FailureBuildRejected FailureCode = "update_build_rejected"
	// FailureBackup is a backup of the database that was not taken.
	FailureBackup FailureCode = "update_backup_failed"
)

// failureError is an error of a job that carries the code of its reason and reads as err does.
type failureError struct {
	code FailureCode
	err  error
}

// Error says what err says.
func (e failureError) Error() string {
	return e.err.Error()
}

// Unwrap returns the error the code was given to.
func (e failureError) Unwrap() error {
	return e.err
}

// failedWith returns err carrying code, nil for no error.
func failedWith(code FailureCode, err error) error {
	if err == nil {
		return nil
	}
	return failureError{code: code, err: err}
}

// failureCodeOf returns the code of the reason err names, a full disk before any other, empty for a reason without one.
func failureCodeOf(err error) FailureCode {
	if errors.Is(err, syscall.ENOSPC) {
		return FailureDiskFull
	}
	var failure failureError
	if errors.As(err, &failure) {
		return failure.code
	}
	return ""
}
