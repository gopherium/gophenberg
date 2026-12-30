// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tarGzOf returns the tar.gz of headers, each file filled with the letter a up to its size.
func tarGzOf(t *testing.T, headers ...tar.Header) *bytes.Buffer {
	t.Helper()
	body := &bytes.Buffer{}
	gzipWriter := gzip.NewWriter(body)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, header := range headers {
		if err := tarWriter.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(bytes.Repeat([]byte("a"), int(header.Size))); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tarWriter.Close(), gzipWriter.Close()); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestUnpackWritesTheFoldersAndTheFiles(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "store")
	archive := tarGzOf(t,
		tar.Header{Name: "empty/", Typeflag: tar.TypeDir, Mode: 0o700},
		tar.Header{Name: "tools/link", Typeflag: tar.TypeReg, Mode: 0o4710, Size: 3},
		tar.Header{Name: "store.json", Typeflag: tar.TypeReg, Mode: 0o600, Size: 2},
	)

	if err := unpack(t.Context(), archive, folder, 5); err != nil {
		t.Fatalf("unpack() error = %v, want the archive taken", err)
	}

	const groupAndOtherBits = 0o077
	for name, want := range map[string]fs.FileMode{
		"empty": fs.ModeDir | 0o700, "tools/link": 0o700, "store.json": 0o600,
	} {
		info, err := os.Stat(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode() &^ groupAndOtherBits; got != want {
			t.Errorf("%s has the mode %v for its owner, want %v", name, got, want)
		}
	}
	if body, err := os.ReadFile(filepath.Join(folder, "tools", "link")); string(body) != "aaa" {
		t.Errorf("tools/link holds %q (%v), want aaa", body, err)
	}
}

func TestUnpackRejectsAnArchiveItCannotTrust(t *testing.T) {
	t.Parallel()

	file := tar.Header{Name: "store.json", Typeflag: tar.TypeReg, Mode: 0o644, Size: 3}
	cutArchive := tarGzOf(t, file)
	cutArchive.Truncate(cutArchive.Len() - 12)
	cutFile := &bytes.Buffer{}
	gzipWriter := gzip.NewWriter(cutFile)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := errors.Join(tarWriter.WriteHeader(&file), gzipWriter.Close()); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		archive *bytes.Buffer
		text    string
	}{
		"no gzip":     {bytes.NewBufferString("an archive"), "gzip: invalid header"},
		"a cut one":   {cutArchive, "unexpected EOF"},
		"a cut file":  {cutFile, "store.json: unexpected EOF"},
		"a file more": {tarGzOf(t, file, tar.Header{Name: "more", Typeflag: tar.TypeReg, Size: 1}), "more than the 3 bytes"},
		"a file twice": {
			tarGzOf(t, tar.Header{Name: "a", Typeflag: tar.TypeReg}, tar.Header{Name: "a", Typeflag: tar.TypeReg}),
			"openat a: file exists",
		},
		"a file in a file": {
			tarGzOf(t, tar.Header{Name: "a", Typeflag: tar.TypeReg}, tar.Header{Name: "a/b", Typeflag: tar.TypeReg}),
			"mkdirat a: file exists",
		},
		"an outside file": {
			tarGzOf(t, tar.Header{Name: "../a", Typeflag: tar.TypeReg}), `"../a" is not a file or a folder of it`,
		},
		"an absolute path": {
			tarGzOf(t, tar.Header{Name: "/a", Typeflag: tar.TypeReg}), `"/a" is not a file or a folder of it`,
		},
		"a link": {
			tarGzOf(t, tar.Header{Name: "a", Typeflag: tar.TypeSymlink, Linkname: "b"}), `"a" is not a file or a folder of it`,
		},
		"a hard link": {
			tarGzOf(t, tar.Header{Name: "a", Typeflag: tar.TypeLink, Linkname: "b"}), `"a" is not a file or a folder of it`,
		},
	} {
		err := unpack(t.Context(), tc.archive, filepath.Join(t.TempDir(), "store"), 3)

		if err == nil || !strings.Contains(err.Error(), tc.text) {
			t.Errorf("unpack() of %s: error = %v, want one saying %q", name, err, tc.text)
		}
	}
}

func TestUnpackRejectsAFolderItCannotMake(t *testing.T) {
	t.Parallel()

	err := unpack(t.Context(), tarGzOf(t), filepath.Join(t.TempDir(), "missing", "store"), 0)

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unpack() error = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestUnpackStopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := unpack(ctx, tarGzOf(t, tar.Header{Name: "a", Typeflag: tar.TypeReg}), filepath.Join(t.TempDir(), "store"), 0)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("unpack() error = %v, want %v", err, context.Canceled)
	}
}
