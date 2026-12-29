// SPDX-License-Identifier: Apache-2.0

package pluginbuildtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/internal/wiring"
)

const (
	// toolsPrefix starts the slash path of the compiler and the linker of a store.
	toolsPrefix = "tools/"
	// compileScript is a compiler that writes an empty archive.
	compileScript = `#!/bin/sh
while [ "$1" != -o ]; do shift; done
: > "$2"
`
	// linkScript is a linker of the program release, whose check runs the script each plugin holds in place of a package.
	linkScript = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1 $2" in
    "-o "*) program="$2" ;;
    "-importcfg "*) importcfg="$2" ;;
    "-X "*.stamp=*) stamp="${2#*=}" ;;
    "-X "*.buildName=*) build_name="${2#*=}" ;;
  esac
  shift
done
{
  echo '#!/bin/sh'
  echo 'if [ "$1" = about ]; then'
  echo "  echo '{\"version\":\"release\",\"build_name\":\"$build_name\",\"stamp\":\"$stamp\"}'"
  echo '  exit'
  echo 'fi'
  while IFS='=' read -r package file; do
    case "$package" in
      "packagefile example.com/plugins/"*) while read -r line; do echo "$line"; done < "$file" ;;
    esac
  done < "$importcfg"
} > "$program"
chmod +x "$program"
`
)

// folderFiles are the contents of the files of a store or a compiled plugin by slash path.
type folderFiles map[string]string

// storeFiles returns the files of a store of release whose compiler and linker are shell scripts.
func storeFiles(t testing.TB, release string) folderFiles {
	t.Helper()
	cfg := wiring.Release
	cfg.TSWiringPath = "plugins.ts"
	source := t.TempDir()
	mainFolder := filepath.Dir(filepath.FromSlash(cfg.GoWiringPath))
	err := errors.Join(
		os.MkdirAll(filepath.Join(source, mainFolder), 0o755), os.Mkdir(filepath.Join(source, "plugins"), 0o755),
		os.WriteFile(filepath.Join(source, mainFolder, "main.go"), []byte("package main\n"), 0o644),
		wire.Run(source, cfg),
	)
	files := folderFiles{
		toolsPrefix + "compile": compileScript,
		toolsPrefix + "link":    strings.Replace(linkScript, "release", release, 1),
	}
	for _, name := range []string{"main.go", "plugins_gen.go", "plugins_index.json"} {
		body, readErr := os.ReadFile(filepath.Join(source, mainFolder, name))
		err = errors.Join(err, readErr)
		files["source/"+filepath.ToSlash(filepath.Join(mainFolder, name))] = string(body)
	}
	if err != nil {
		t.Fatalf("writing the source of the store: %v", err)
	}
	files["store.json"] = marshal(t, map[string]any{
		"format": 1, "version": release, "commit": "0123abcd", "files": files.checksums(), "wiring": cfg,
		"variable_names": []string{version.StampVariable, version.CommitVariable, version.BuildNameVariable},
		"build_info": debug.BuildInfo{
			Path:     "github.com/gopherium/gophenberg/cmd/gophenberg",
			Settings: []debug.BuildSetting{{Key: "GOARCH", Value: runtime.GOARCH}, {Key: "GOOS", Value: runtime.GOOS}},
		},
		"main": map[string]any{
			"language_version": "go1.27", "go_files": []string{"main.go", "plugins_gen.go"},
			"embedded_files": map[string][]string{"plugins_index.json": {"plugins_index.json"}},
		},
	})
	return files
}

// checksums returns the SHA-256 in hex of each file.
func (f folderFiles) checksums() map[string]string {
	checksums := map[string]string{}
	for path, body := range f {
		checksums[path] = checksumOf([]byte(body))
	}
	return checksums
}

// write writes the files into folder.
func (f folderFiles) write(t testing.TB, folder string) {
	t.Helper()
	for path, body := range f {
		file := filepath.Join(folder, filepath.FromSlash(path))
		err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), writeFile(file, []byte(body), modeOf(path)))
		if err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}
}

// writeFile writes body into file while no process starts, which would inherit the open file and keep it busy.
func writeFile(file string, body []byte, mode fs.FileMode) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(file, body, mode)
}

// WriteScript writes a script a person can run into file, never while a process starts.
func WriteScript(file, script string) error {
	return writeFile(file, []byte(script), 0o755)
}

// modeOf returns the mode of the file at the slash path path, which a person can run when it is a tool.
func modeOf(path string) fs.FileMode {
	if strings.HasPrefix(path, toolsPrefix) {
		return 0o755
	}
	return 0o644
}

// pack returns the archive of the files and its entry in a list, its address left out.
func (f folderFiles) pack(t testing.TB) ([]byte, catalog.Archive) {
	t.Helper()
	var headers []tar.Header
	for _, path := range slices.Sorted(maps.Keys(f)) {
		headers = append(headers, tar.Header{Name: path, Typeflag: tar.TypeReg, Mode: int64(modeOf(path))})
	}
	return f.packAs(t, headers...)
}

// packAs returns the archive of the files under headers, each one's size taken from its file, and its entry in a list.
func (f folderFiles) packAs(t testing.TB, headers ...tar.Header) ([]byte, catalog.Archive) {
	t.Helper()
	var archiveBody bytes.Buffer
	gzipWriter := gzip.NewWriter(&archiveBody)
	tarWriter := tar.NewWriter(gzipWriter)
	var unpackedSize int64
	for _, header := range headers {
		body := f[header.Name]
		header.Size = int64(len(body))
		unpackedSize += header.Size
		err := tarWriter.WriteHeader(&header)
		if err == nil {
			_, err = tarWriter.Write([]byte(body))
		}
		if err != nil {
			t.Fatalf("packing %s: %v", header.Name, err)
		}
	}
	if err := errors.Join(tarWriter.Close(), gzipWriter.Close()); err != nil {
		t.Fatalf("packing: %v", err)
	}
	return archiveBody.Bytes(), catalog.Archive{
		Size: int64(archiveBody.Len()), UnpackedSize: unpackedSize, Checksum: checksumOf(archiveBody.Bytes()),
	}
}

// checksumOf returns the SHA-256 of body in hex.
func checksumOf(body []byte) string {
	checksum := sha256.Sum256(body)
	return hex.EncodeToString(checksum[:])
}

// marshal returns v as JSON.
func marshal(t testing.TB, v any) string {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("writing %T: %v", v, err)
	}
	return string(body)
}
