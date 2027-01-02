// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"syscall"
)

// FailureCode names why a job failed, which the admin shows as a sentence in the language of the reader.
type FailureCode string

const (
	// FailureDiskFull is a disk with no room left for what a step writes.
	FailureDiskFull FailureCode = "update_disk_full"
	// FailureDownloadUnavailable is a site that answered the request for the archive with anything but the archive.
	FailureDownloadUnavailable FailureCode = "update_download_unavailable"
	// FailureDownloadStopped is a download that did not start or did not end.
	FailureDownloadStopped FailureCode = "update_download_stopped"
	// FailureChecksumMismatch is an archive whose checksum is not the one the release record names.
	FailureChecksumMismatch FailureCode = "update_checksum_mismatch"
	// FailureUnsigned is an archive that no key of the key list signed.
	FailureUnsigned FailureCode = "update_unsigned"
	// FailureArchiveTooLarge is an archive with more bytes than the download may take.
	FailureArchiveTooLarge FailureCode = "update_archive_too_large"
	// FailureArchiveRejected is an archive that cannot be read or holds what no release holds.
	FailureArchiveRejected FailureCode = "update_archive_rejected"
	// FailureBuildRejected is a build that does not run or says it is another one.
	FailureBuildRejected FailureCode = "update_build_rejected"
	// FailureBackup is a backup of the database that was not taken.
	FailureBackup FailureCode = "update_backup_failed"
	// FailureStopped is a job that was stopped before its switch.
	FailureStopped FailureCode = "update_stopped"
)

// failureCodeError is an error of a job that carries the code of its reason and reads as err does.
type failureCodeError struct {
	code FailureCode
	err  error
}

// Error says what err says.
func (e failureCodeError) Error() string {
	return e.err.Error()
}

// Unwrap returns the error the code was given to.
func (e failureCodeError) Unwrap() error {
	return e.err
}

// withFailureCode returns err carrying code, nil for no error.
func withFailureCode(code FailureCode, err error) error {
	if err == nil {
		return nil
	}
	return failureCodeError{code: code, err: err}
}

// withStoppedJobCode returns err carrying the code of a stopped job once ctx is done, err as it is otherwise.
func withStoppedJobCode(ctx context.Context, err error) error {
	if ctx.Err() == nil {
		return err
	}
	return withFailureCode(FailureStopped, err)
}

// withReadFailureCode returns err, a failed read of a source, carrying code unless a file of this server gave err.
func withReadFailureCode(code FailureCode, err error) error {
	var fileError *fs.PathError
	if errors.As(err, &fileError) {
		return err
	}
	return withFailureCode(code, err)
}

// failureCodeReader reads from source and gives each error it returns, except the end of source, the failure code.
type failureCodeReader struct {
	source io.Reader
	code   FailureCode
}

// Read reads from the source and returns its end as it is and any other error as withReadFailureCode does.
func (r failureCodeReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	if errors.Is(err, io.EOF) {
		return n, err
	}
	return n, withReadFailureCode(r.code, err)
}

// failureCodeOf returns the code of the reason err names, a full disk before any other, empty for a reason without one.
func failureCodeOf(err error) FailureCode {
	if errors.Is(err, syscall.ENOSPC) {
		return FailureDiskFull
	}
	var codeError failureCodeError
	if errors.As(err, &codeError) {
		return codeError.code
	}
	return ""
}
