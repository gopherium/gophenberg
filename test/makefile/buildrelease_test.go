// SPDX-License-Identifier: Apache-2.0

package makefile_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// standInMain prints the build facts for about -json, as the real binary does, and the admin page otherwise.
const standInMain = `package main

import (
	"fmt"
	"os"

	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/internal/webui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "about" {
		fmt.Printf("{\"schema\":1,\"name\":\"gophenberg\",\"version\":\"0.20.0\",\"build_name\":%q,\"commit\":%q,"+
			"\"stamp\":%q,\"minimum_version\":\"0.19.0\",\"postgresql\":15,\"kits\":[\"0.9.0\"]}\n",
			version.BuildName(), version.Commit(), version.Stamp())
		return
	}
	fmt.Print(webui.Page())
}
`

// releaseRepo returns a git repository the release targets run in, with stand-ins and an admin build that shows page.
func releaseRepo(t *testing.T, page string) string {
	t.Helper()
	for _, tool := range []string{"make", "go", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH, so make build-release cannot be exercised here", tool)
		}
	}
	root := t.TempDir()
	files := map[string]string{
		"Makefile":                      repositoryFile(t, "Makefile"),
		"go.mod":                        "module github.com/gopherium/gophenberg\n\ngo 1.27.1\n",
		"LICENSE":                       "the Apache License\n",
		"NOTICE":                        "the notice\n",
		"LICENSES/GPL-3.0.txt":          "the GPLv3\n",
		"frontend/dist/index.html":      page,
		"frontend/dist/licenses.txt":    "the licenses of the npm packages\n",
		"internal/webui/dist/stale.txt": "left by an older build\n",
		"internal/webui/embed.go": "//go:build embedweb\n\npackage webui\n\nimport _ \"embed\"\n\n" +
			"//go:embed dist/index.html\nvar page string\n\nfunc Page() string { return page }\n",
		"internal/webui/plain.go": "//go:build !embedweb\n\npackage webui\n\nfunc Page() string { return \"no admin\" }\n",
		"internal/webui/release_test.go": "//go:build embedweb\n\npackage webui\n\n" +
			"import (\n\t\"strings\"\n\t\"testing\"\n)\n\n" +
			"func TestPage(t *testing.T) {\n\tif !strings.Contains(Page(), \"built admin\") {\n" +
			"\t\tt.Fatal(\"the page is not the built admin\")\n\t}\n}\n",
		"internal/version/version.go": "package version\n\nvar stamp, commit string\n\nvar buildName = \"not set\"\n\n" +
			"func Stamp() string { return stamp }\n\nfunc Commit() string { return commit }\n\n" +
			"func BuildName() string { return buildName }\n",
		"cmd/gophenberg/main.go":       standInMain,
		"cmd/licensetool/libraries.go": repositoryFile(t, "cmd", "licensetool", "libraries.go"),
		"cmd/licensetool/main.go":      repositoryFile(t, "cmd", "licensetool", "main.go"),
		"cmd/storetool/main.go":        standInStoretool,
		"bin/pnpm":                     "#!/bin/sh\nprintf '%s\\n' \"$*\" > pnpm-args\n",
	}
	for path, body := range files {
		writeFile(t, filepath.Join(root, path), body)
	}
	if err := os.Chmod(filepath.Join(root, "bin", "pnpm"), 0o755); err != nil {
		t.Fatalf("making the stand-in pnpm runnable: %v", err)
	}
	runGit(t, root, []string{"init", "-q"}, []string{"add", "-A"}, commitStep())
	return root
}

// repositoryFile returns the content of a file of this repository, at its path from the root.
func repositoryFile(t *testing.T, path ...string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", filepath.Join(path...)))
	if err != nil {
		t.Fatalf("reading a file of the repository: %v", err)
	}
	return string(content)
}

// releaseIn runs make in the repository with its stand-in pnpm first on PATH.
func releaseIn(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	path := "PATH=" + filepath.Join(root, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
	return makeIn(t, root, false, append(args, path)...)
}

// platformFolder names the folder make build-release writes a platform's binary into.
func platformFolder(platform string) string {
	return strings.Replace(platform, "/", "_", 1)
}

func TestMakeBuildReleaseBuildsEachPlatformWithTheBuiltAdminInside(t *testing.T) {
	t.Parallel()

	root := releaseRepo(t, "<p>the built admin</p>")
	host, other := runtime.GOOS+"/"+runtime.GOARCH, "linux/arm64"
	if host == other {
		other = "linux/amd64"
	}

	out, err := releaseIn(t, root, "build-release", "RELEASE_PLATFORMS="+host+" "+other)

	if err != nil {
		t.Fatalf("make build-release = %v with output %q", err, out)
	}
	if args, err := os.ReadFile(filepath.Join(root, "pnpm-args")); err != nil ||
		string(args) != "--filter @gophenberg/frontend build\n" {
		t.Errorf("pnpm ran with %q (%v), want the admin app built", args, err)
	}
	if _, err := os.Stat(filepath.Join(root, "internal", "webui", "dist", "stale.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an older admin copy stayed beside the new one: %v", err)
	}
	binary := filepath.Join(root, "dist", platformFolder(host), "gophenberg")
	if printed, err := exec.Command(binary).Output(); err != nil || string(printed) != "<p>the built admin</p>" {
		t.Errorf("the %s binary printed %q (%v), want the built admin page inside it", host, printed, err)
	}
	if _, err := os.Stat(filepath.Join(root, "dist", platformFolder(other), "gophenberg")); err != nil {
		t.Errorf("no %s binary: %v", other, err)
	}
	settings, err := exec.Command("go", "version", "-m", binary).Output()
	for _, want := range []string{"-tags=embedweb", "-trimpath=true", "CGO_ENABLED=0"} {
		if err != nil || !strings.Contains(string(settings), want) {
			t.Errorf("the binary was built with %q (%v), want %s", settings, err, want)
		}
	}
	if strings.Contains(string(settings), "vcs.revision") {
		t.Errorf("the binary carries the commit it was built from, %q, want no version control facts", settings)
	}
}

func TestMakeBuildReleaseBuildsWhatAStoreCanLinkAgain(t *testing.T) {
	t.Parallel()

	root := releaseRepo(t, "<p>the built admin</p>")

	out, err := releaseIn(t, root, "build-release")

	if err != nil {
		t.Fatalf("make build-release = %v with output %q", err, out)
	}
	binary := filepath.Join(root, "dist", platformFolder(runtime.GOOS+"/"+runtime.GOARCH), "gophenberg")
	settings, err := exec.Command("go", "version", "-m", binary).Output()
	if err != nil || !strings.Contains(string(settings), "-gcflags=all=-dwarf=false\n") {
		t.Errorf("the binary was built with %q (%v), want no debug tables in any package", settings, err)
	}
	if buildID, err := exec.Command("go", "tool", "buildid", binary).Output(); err != nil || string(buildID) != "\n" {
		t.Errorf("the binary has the build id %q (%v), want none", buildID, err)
	}
	facts, err := exec.Command(binary, "about").Output()
	if err != nil || !strings.Contains(string(facts), `"build_name":""`) {
		t.Errorf("the binary answers %q (%v), want its build name set to nothing", facts, err)
	}
}

func TestMakeBuildReleaseStopsWhenTheCopiedAdminFailsTheReleaseCheck(t *testing.T) {
	t.Parallel()

	root := releaseRepo(t, "<p>a page that holds no admin</p>")

	out, err := releaseIn(t, root, "build-release")

	if err == nil || !strings.Contains(out, "the page is not the built admin") {
		t.Errorf("make build-release = %v with output %q, want it stopped by the release check", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "dist")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("make build-release built binaries over an admin that failed its check: %v", err)
	}
}
