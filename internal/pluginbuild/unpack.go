// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"syscall"
)

// unpacker writes the entries of a packed store or plugin into the folder of tree.
type unpacker struct {
	reader *tar.Reader
	tree   *os.Root
	// maxSize is the most bytes all files can have together, and sizeLeft is what the entries so far left of it.
	maxSize, sizeLeft int64
}

// unpack writes the folders and files of the tar.gz archive, maxSize bytes at most, into folder, which it makes.
func unpack(ctx context.Context, archive io.Reader, folder string, maxSize int64) error {
	_ = os.Mkdir(folder, 0o755)
	tree, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	gzipReader, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	u := &unpacker{reader: tar.NewReader(gzipReader), tree: tree, maxSize: maxSize, sizeLeft: maxSize}
	for {
		header, err := u.reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err := cmp.Or(err, ctx.Err()); err != nil {
			return err
		}
		if err := u.writeEntry(header); err != nil {
			return err
		}
	}
}

// writeEntry writes the folder or file of header, rejecting any other entry and more than the archive may hold.
func (u *unpacker) writeEntry(header *tar.Header) error {
	name := filepath.FromSlash(path.Clean(header.Name))
	isLocal := filepath.IsLocal(name)
	switch {
	case isLocal && header.Typeflag == tar.TypeDir:
		return u.tree.MkdirAll(name, 0o755)
	case !isLocal || header.Typeflag != tar.TypeReg:
		return fmt.Errorf("its entry %q is not a file or a folder of it", header.Name)
	case header.Size > u.sizeLeft:
		return fmt.Errorf("its files have more than the %d bytes the list names", u.maxSize)
	}
	u.sizeLeft -= header.Size
	return cmp.Or(u.tree.MkdirAll(filepath.Dir(name), 0o755), u.writeFile(name, modeOf(header)))
}

// modeOf returns the mode the file of header is written with, which every user can run when its owner can.
func modeOf(header *tar.Header) fs.FileMode {
	if header.Mode&0o100 != 0 {
		return 0o755
	}
	return 0o644
}

// writeFile writes the entry the reader is at into the new file name while no process starts and keeps the file busy.
func (u *unpacker) writeFile(name string, mode fs.FileMode) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	file, err := u.tree.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, u.reader)
	if err := cmp.Or(err, file.Close()); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
