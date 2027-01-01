// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"io"
	"strings"
	"syscall"
	"testing"
)

// failingWriter is a file whose writes fail with err.
type failingWriter struct{ err error }

// Write writes nothing and returns the error of w.
func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestCopyBlamesTheDownloadOnlyForWhatTheSiteDid(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file io.Writer
		code FailureCode
	}{
		"a full disk":                {file: failingWriter{err: syscall.ENOSPC}, code: FailureDiskFull},
		"a write the server refuses": {file: failingWriter{err: syscall.EFBIG}, code: ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := FileDownload{Cap: 100}.copy(test.file, strings.NewReader("an archive"))

			if got := failureCodeOf(err); err == nil || got != test.code {
				t.Errorf("copy() = %v with the code %q, want an error with the code %q", err, got, test.code)
			}
		})
	}
}
