// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"github.com/gopherium/gophenberg/internal/signature"
	"github.com/gopherium/gophenberg/internal/update"
)

// failingWriter is a file whose writes fail with err.
type failingWriter struct{ err error }

// Write writes nothing and returns the error of w.
func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestCopyGivesAFailedWriteNoDownloadCode(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file io.Writer
		code FailureCode
	}{
		"a full disk":                            {file: failingWriter{err: syscall.ENOSPC}, code: FailureDiskFull},
		"a file over the size limit of the disk": {file: failingWriter{err: syscall.EFBIG}, code: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := FileDownload{Cap: 100}.copy(tc.file, strings.NewReader("an archive"))

			if got := failureCodeOf(err); err == nil || got != tc.code {
				t.Errorf("copy() = %v with the code %q, want an error with the code %q", err, got, tc.code)
			}
		})
	}
}

func TestFollowHTTPSSaysThatADownloadWithTooManyRedirectsIsUnavailable(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodGet, "https://example.com/gophenberg.tar.gz", nil)

	err := followHTTPS(request, make([]*http.Request, maxRedirects))

	if code := failureCodeOf(err); code != FailureDownloadUnavailable {
		t.Errorf("followHTTPS() = %v with the code %q, want the code %q", err, code, FailureDownloadUnavailable)
	}
}

// unreadableArchive is an archive on a disk that fails once the archive was read from its start readablePasses times.
type unreadableArchive struct {
	archive        *strings.Reader
	readablePasses int
}

// Read reads from the archive, or returns the error of the disk once no readable pass is left.
func (a *unreadableArchive) Read(p []byte) (int, error) {
	if a.readablePasses == 0 {
		return 0, &fs.PathError{Op: "read", Path: "0.21.0.partial", Err: syscall.EIO}
	}
	return a.archive.Read(p)
}

// Seek moves to offset in the archive and ends a readable pass.
func (a *unreadableArchive) Seek(offset int64, whence int) (int64, error) {
	a.readablePasses--
	return a.archive.Seek(offset, whence)
}

func TestCheckReportsADiskItCannotReadInsteadOfBlamingTheArchive(t *testing.T) {
	t.Parallel()

	const archive = "an archive"
	checksum, err := signature.Checksum(strings.NewReader(archive))
	if err != nil {
		t.Fatalf("taking the checksum of the archive: %v", err)
	}
	for name, readablePasses := range map[string]int{"for its checksum": 0, "for its signature": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			file := &unreadableArchive{archive: strings.NewReader(archive), readablePasses: readablePasses}

			err := Download{Artifact: update.Artifact{Checksum: checksum}}.check(file)

			if got := failureCodeOf(err); !errors.Is(err, syscall.EIO) || got != "" {
				t.Errorf("check() = %v with the code %q, want the error of the disk with no code", err, got)
			}
		})
	}
}
