// SPDX-License-Identifier: Apache-2.0

package makefile_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// standInStoretool writes a small store into the new folder -out names, or fails when the repository holds no-space.
const standInStoretool = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	folder := os.Args[4]
	if _, err := os.Stat("no-space"); err == nil {
		fmt.Fprintln(os.Stderr, "storetool: no space left")
		os.Exit(1)
	}
	if err := os.Mkdir(folder, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "storetool:", err)
		os.Exit(1)
	}
	for name, mode := range map[string]os.FileMode{
		"packages/fmt.a": 0o644, "store.json": 0o644, "tools/compile": 0o755, "tools/link": 0o755,
	} {
		path := filepath.Join(folder, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, []byte(strings.Join(os.Args[1:], " ")), mode)
	}
}
`

// failingTar stands in for a GNU tar that writes the start of the archive after -cf and stops.
const failingTar = `#!/bin/sh
if [ "$1" = --version ]; then echo 'tar (GNU tar) 1.35'; exit; fi
while [ "$1" != -cf ]; do shift; done
echo 'the start' > "$2"
echo 'tar: no space left' >&2
exit 2
`

func TestMakeReleaseStorePacksTheStoreOfTheReleaseProgramTheSameWayEveryTime(t *testing.T) {
	t.Parallel()

	root := storeRepo(t)
	platform := platformFolder(runtime.GOOS + "/" + runtime.GOARCH)
	epoch := "RELEASE_EPOCH=" + strconv.Itoa(releaseEpoch)

	firstArchive := packedStore(t, root, "build-release", "release-store", epoch)

	entries := readArchive(t, firstArchive)
	var layout []string
	for _, entry := range entries {
		layout = append(layout, fmt.Sprintf("%o %s", entry.header.Mode, entry.header.Name))
		if entry.header.Uid != 0 || entry.header.Gid != 0 || entry.header.ModTime.Unix() != releaseEpoch {
			t.Errorf("%s belongs to %d:%d at %v, want 0:0 at %d", entry.header.Name, entry.header.Uid,
				entry.header.Gid, entry.header.ModTime, releaseEpoch)
		}
	}
	wantLayout := []string{"644 LICENSE", "755 LICENSES/", "644 LICENSES/GPL-3.0.txt", "644 LICENSES/Go-LICENSE.txt",
		"644 LICENSES/Go-PATENTS.txt", "644 NOTICE", "755 packages/", "644 packages/fmt.a", "644 store.json",
		"755 tools/", "755 tools/compile", "755 tools/link"}
	if !slices.Equal(layout, wantLayout) {
		t.Fatalf("the archive holds %q, want %q at its root, sorted by name", layout, wantLayout)
	}
	for _, name := range []string{"LICENSE", "PATENTS"} {
		packedText := entryNamed(t, entries, "LICENSES/Go-"+name+".txt").body
		if !bytes.Equal(packedText, goRootFile(t, root, name)) {
			t.Errorf("LICENSES/Go-%s.txt starts %.80q, want the %s of the Go that built the store", name, packedText, name)
		}
	}
	folder := "dist/gophenberg-store_0.20.0_" + platform
	wantArgs := "-program dist/" + platform + "/gophenberg -out " + folder
	if args := string(entryNamed(t, entries, "store.json").body); args != wantArgs {
		t.Errorf("storetool ran with %q, want %q", args, wantArgs)
	}
	if _, err := os.Stat(filepath.Join(root, folder, "store.json")); err != nil {
		t.Errorf("the unpacked store is gone: %v", err)
	}
	if secondArchive := packedStore(t, root, "release-store", epoch); !bytes.Equal(secondArchive, firstArchive) {
		t.Error("a second run packed different bytes, want the same archive every time")
	}
}

func TestMakeReleaseStoreWaitsForTheTargetThatBuildsItsProgram(t *testing.T) {
	t.Parallel()

	for _, buildTarget := range []string{"build-release", "release-archives"} {
		packedStore(t, storeRepo(t), "-j2", "release-store", buildTarget)
	}
}

func TestMakeReleaseStoreAsksForAReleaseProgramFirst(t *testing.T) {
	t.Parallel()

	out, err := releaseIn(t, storeRepo(t), "-s", "release-store")

	wantMessage := "dist/" + platformFolder(runtime.GOOS+"/"+runtime.GOARCH) +
		"/gophenberg is missing, so run make build-release first"
	if err == nil || !strings.Contains(out, wantMessage) {
		t.Errorf("make release-store = %v with output %q, want it stopped with %q", err, out, wantMessage)
	}
}

func TestMakeReleaseStoreCallsNoProgramMissingThatOnlyLacksItsRunBit(t *testing.T) {
	t.Parallel()

	root := storeRepo(t)
	writeFile(t, filepath.Join(root, "dist", platformFolder(runtime.GOOS+"/"+runtime.GOARCH), "gophenberg"), "")

	out, err := releaseIn(t, root, "-s", "release-store")

	if err == nil || !strings.Contains(out, "ermission denied") || strings.Contains(out, "is missing") {
		t.Errorf("make release-store = %v with output %q, want it stopped by the missing permission alone", err, out)
	}
}

func TestMakeReleaseStoreLeavesNoArchiveOfAnOlderStoreWhenItFails(t *testing.T) {
	t.Parallel()

	root := storeRepo(t)
	packedStore(t, root, "build-release", "release-store")
	writeFile(t, filepath.Join(root, "no-space"), "")

	out, err := releaseIn(t, root, "release-store")

	if err == nil || !strings.Contains(out, "storetool: no space left") {
		t.Errorf("make release-store = %v with output %q, want it stopped with what storetool said", err, out)
	}
	remainingPaths, err := filepath.Glob(filepath.Join(root, "dist", "gophenberg-store_*"))
	if err != nil || remainingPaths != nil {
		t.Errorf("a failed make release-store left %q (%v), want no store", remainingPaths, err)
	}
}

func TestMakeReleaseStoreLeavesNoArchiveItCouldNotFinish(t *testing.T) {
	t.Parallel()

	root := storeRepo(t)
	writeTool(t, root, "gtar", failingTar)

	out, err := releaseIn(t, root, "build-release", "release-store", "TAR=gtar")

	if err == nil || !strings.Contains(out, "tar: no space left") {
		t.Errorf("make release-store = %v with output %q, want it stopped with what tar said", err, out)
	}
	archives, err := filepath.Glob(filepath.Join(root, "dist", "*.tar.gz*"))
	if err != nil || archives != nil {
		t.Errorf("a tar that stopped left the archives %q (%v), want none", archives, err)
	}
}

func TestMakeReleaseStoreStopsWithoutGNUTar(t *testing.T) {
	t.Parallel()

	root := storeRepo(t)
	writeTool(t, root, "bsdtar", "#!/bin/sh\necho 'bsdtar 3.5.3 - libarchive 3.5.3'\n")

	out, err := releaseIn(t, root, "release-store", "TAR=bsdtar")

	if err == nil || !strings.Contains(out, "make release-store needs GNU tar") || !strings.Contains(out, "TAR=gtar") {
		t.Errorf("make release-store with bsdtar = %v with output %q, want it stopped, naming GNU tar and TAR=gtar", err, out)
	}
}

func TestMakeReleaseStoreRunsOnLinuxOnly(t *testing.T) {
	t.Parallel()

	root := archivesRepo(t)
	writeTool(t, root, "bsdtar", "#!/bin/sh\necho 'bsdtar 3.5.3 - libarchive 3.5.3'\n")

	out, err := releaseIn(t, root, "release-store", "TAR=bsdtar", "GOOS=darwin")

	if err == nil || !strings.Contains(out, "make release-store runs on Linux only") || strings.Contains(out, "GNU tar") {
		t.Errorf("make release-store on macOS = %v with output %q, want it stopped for the system alone", err, out)
	}
}

// storeRepo returns a release repository for a test of make release-store, skipping on a system other than Linux.
func storeRepo(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("make release-store runs on Linux only, so it cannot be exercised here")
	}
	return packingRepo(t)
}

// goRootFile returns the bytes of the named file of the Go installation that builds the repository.
func goRootFile(t *testing.T, root, name string) []byte {
	t.Helper()
	cmd := exec.Command("go", "env", "GOROOT")
	cmd.Dir = root
	goRoot, err := cmd.Output()
	if err != nil {
		t.Fatalf("asking go for its folder: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goRoot)), name))
	if err != nil {
		t.Fatalf("reading %s of Go: %v", name, err)
	}
	return body
}

// writeTool writes the script under name into the folder of the repository that is first on PATH.
func writeTool(t *testing.T, root, name, script string) {
	t.Helper()
	path := filepath.Join(root, "bin", name)
	writeFile(t, path, script)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("making the stand-in %s runnable: %v", name, err)
	}
}

// packedStore runs make with the arguments and returns the bytes of the packed store of this machine's platform.
func packedStore(t *testing.T, root string, args ...string) []byte {
	t.Helper()
	if out, err := releaseIn(t, root, args...); err != nil {
		t.Fatalf("make %v = %v with output %q", args, err, out)
	}
	name := "gophenberg-store_0.20.0_" + platformFolder(runtime.GOOS+"/"+runtime.GOARCH) + ".tar.gz"
	archive, err := os.ReadFile(filepath.Join(root, "dist", name))
	if err != nil {
		t.Fatalf("reading the packed store: %v", err)
	}
	return archive
}
