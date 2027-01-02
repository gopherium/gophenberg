// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"syscall"
	"testing"
	"testing/iotest"
)

// uncompressedArchive returns a tar.gz of a gophenberg binary holding body, not compressed.
func uncompressedArchive(t *testing.T, body string) []byte {
	t.Helper()
	var archiveBytes bytes.Buffer
	gzipWriter, _ := gzip.NewWriterLevel(&archiveBytes, gzip.NoCompression)
	tarWriter := tar.NewWriter(gzipWriter)
	header := &tar.Header{Name: binaryName, Mode: 0o755, Typeflag: tar.TypeReg, Size: int64(len(body))}
	if err := tarWriter.WriteHeader(header); err != nil {
		t.Fatalf("writing the header of the binary: %v", err)
	}
	if _, err := io.WriteString(tarWriter, body); err != nil {
		t.Fatalf("writing the body of the binary: %v", err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatalf("closing the archive: %v", err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatalf("closing the compressed archive: %v", err)
	}
	return archiveBytes.Bytes()
}

func TestUnpackGivesAFailingDiskNoCode(t *testing.T) {
	t.Parallel()

	archive := uncompressedArchive(t, "the Gophenberg binary")
	diskError := &fs.PathError{Op: "read", Path: "0.21.0.partial", Err: syscall.EIO}
	binaryIndex := bytes.Index(archive, []byte("the Gophenberg"))
	for name, readableBytes := range map[string]int{
		"before the archive": 0, "in the header of a file": binaryIndex - 100, "in the body of a file": binaryIndex + 3,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			brokenArchive := io.MultiReader(bytes.NewReader(archive[:readableBytes]), iotest.ErrReader(diskError))
			err := Unpack(brokenArchive, filepath.Join(t.TempDir(), "0.21.0"))

			if got := failureCodeOf(err); !errors.Is(err, syscall.EIO) || got != "" {
				t.Errorf("Unpack() = %v with the code %q, want the error of the disk with no code", err, got)
			}
		})
	}
}
