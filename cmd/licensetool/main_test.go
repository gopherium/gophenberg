// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole/testkit"
)

// runTool runs licensetool in process and returns its exit code and its standard error.
func runTool(args ...string) (int, string) {
	var stderr strings.Builder
	code := run(args, &stderr)
	return code, stderr.String()
}

// writeFile writes content to the file name below dir, with the folders it needs.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(content), 0o644)); err != nil {
		t.Fatalf("writing %s: %v", file, err)
	}
}

// readFile returns the content of file.
func readFile(t *testing.T, file string) string {
	t.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("reading %s: %v", file, err)
	}
	return string(content)
}

// removeAll removes name and what is in it.
func removeAll(t *testing.T, name string) {
	t.Helper()
	if err := os.RemoveAll(name); err != nil {
		t.Fatalf("removing %s: %v", name, err)
	}
}

// forbidReading takes every permission from file, and skips the test for root, who reads it all the same.
func forbidReading(t *testing.T, file string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads a file without permissions, so the failure cannot be shown")
	}
	if err := os.Chmod(file, 0o000); err != nil {
		t.Fatalf("closing %s: %v", file, err)
	}
}

// enterRepository goes into a new repository whose program imports each package of libraryFiles, a module@version/path.
func enterRepository(t *testing.T, libraryFiles map[string]string) {
	t.Helper()
	dir := t.TempDir()
	goMod, program := "module example.com/site/program\n\ngo 1.27.1\n", "package main\n\n"
	isRequired := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(libraryFiles)) {
		writeFile(t, dir, "libraries/"+name, libraryFiles[name])
		modulePath, rest, _ := strings.Cut(name, "@")
		version, file, _ := strings.Cut(rest, "/")
		if !isRequired[modulePath] {
			isRequired[modulePath] = true
			goMod += fmt.Sprintf("\nrequire %[1]s %[2]s\n\nreplace %[1]s => ./libraries/%[1]s@%[2]s\n", modulePath, version)
			writeFile(t, dir, "libraries/"+modulePath+"@"+version+"/go.mod", "module "+modulePath+"\n\ngo 1.27.1\n")
		}
		if path.Ext(file) == ".go" {
			program += fmt.Sprintf("import _ %q\n", path.Join(modulePath, path.Dir(file)))
		}
	}
	writeFile(t, dir, "go.mod", goMod)
	writeFile(t, dir, "cmd/program/main.go", program+"\nfunc main() {}\n")
	writeFile(t, dir, "LICENSES/GPL-3.0.txt", "The license of the admin.\n")
	writeFile(t, dir, "internal/webui/dist/licenses.txt", "The licenses of the npm packages.\n")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Chdir(dir)
}

// buildProgram builds the program of the working folder for platform with flags and returns its file.
func buildProgram(t *testing.T, platform string, flags ...string) string {
	t.Helper()
	goos, goarch, _ := strings.Cut(platform, "/")
	args := append(append([]string{"build", "-o", "program"}, flags...), "./cmd/program")
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the program for %s: %v, %s", platform, err, out)
	}
	return "program"
}

// writtenTexts returns the text of each file in the folder texts, by name, and wants no file to have a run bit.
func writtenTexts(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("texts/*")
	if err != nil {
		t.Fatalf("listing the written texts: %v", err)
	}
	texts := map[string]string{}
	for _, file := range files {
		if info, err := os.Stat(file); err != nil || info.Mode()&0o111 != 0 {
			t.Errorf("%s is %v (%v), want a file without a run bit", file, info, err)
		}
		texts[filepath.Base(file)] = readFile(t, file)
	}
	return texts
}

// headings returns what follows prefix in each line of text that starts with it.
func headings(text, prefix string) []string {
	var names []string
	for line := range strings.Lines(text) {
		if name, hasPrefix := strings.CutPrefix(line, prefix); hasPrefix {
			names = append(names, strings.TrimSpace(name))
		}
	}
	return names
}

// goRoot returns the folder of the Go that builds the programs of the tests.
func goRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatalf("asking go for its folder: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func TestRunWritesTheLicenseTextsOfEverythingInTheProgram(t *testing.T) {
	enterRepository(t, map[string]string{
		"example.org/mailer@v1.4.0/mailer.go":            "package mailer\n",
		"example.org/mailer@v1.4.0/LICENSE":              "The license of mailer.\n",
		"example.org/mailer@v1.4.0/queue/retry/retry.go": "package retry\n",
		"example.org/mailer@v1.4.0/queue/COPYING":        "The license of queue.\n",
		"example.org/mailer@v1.4.0/queue/retry/NOTICE":   "The notice of retry.\n",
		"example.org/mailer@v1.4.0/testdata/LICENSE":     "The license of a test file.\n",
		"example.com/site/program/sdk@v0.3.0/sdk.go":     "package sdk\n",
		"example.com/site/programkit@v0.5.0/kit.go":      "package programkit\n",
		"example.com/site/programkit@v0.5.0/LICENSE":     "The license of programkit.\n",
	})
	if err := os.Chmod("LICENSES/GPL-3.0.txt", 0o755); err != nil {
		t.Fatalf("giving a text of the repository a run bit: %v", err)
	}

	code, stderr := runTool("-program", buildProgram(t, "linux/amd64"), "-out", "texts")

	if code != 0 || stderr != "" {
		t.Fatalf("run() = %d, %q, want 0 and nothing said", code, stderr)
	}
	wantTexts := map[string]string{
		"GPL-3.0.txt":    "The license of the admin.\n",
		"Go-LICENSE.txt": readFile(t, filepath.Join(goRoot(t), "LICENSE")),
		"Go-PATENTS.txt": readFile(t, filepath.Join(goRoot(t), "PATENTS")),
		"Go-libraries.txt": `The license texts of the Go libraries in this program.

================================================================================
example.com/site/programkit v0.5.0, LICENSE
================================================================================

The license of programkit.

================================================================================
example.org/mailer v1.4.0, LICENSE
================================================================================

The license of mailer.

================================================================================
example.org/mailer v1.4.0, queue/COPYING
================================================================================

The license of queue.

================================================================================
example.org/mailer v1.4.0, queue/retry/NOTICE
================================================================================

The notice of retry.
`,
		"npm-packages.txt": "The licenses of the npm packages.\n",
	}
	if texts := writtenTexts(t); !maps.Equal(texts, wantTexts) {
		t.Errorf("licensetool wrote %q, want %q", texts, wantTexts)
	}
}

func TestRunWritesATextThatSeveralLibrariesShareOnce(t *testing.T) {
	enterRepository(t, map[string]string{
		"example.org/sameb@v1.0.0/sameb.go":      "package sameb\n",
		"example.org/sameb@v1.0.0/LICENSE":       "The same words.\n\nOver two lines.\n",
		"example.org/samea/v2@v2.1.0/samea.go":   "package samea\n",
		"example.org/samea/v2@v2.1.0/LICENSE.md": "The same words.\r\n\r\nOver two lines.\r\n\r\n",
		"example.org/samea/v2@v2.1.0/NOTICE":     "  Words with a space before them",
		"example.org/other@v1.0.0/other.go":      "package other\n",
		"example.org/other@v1.0.0/LICENSE":       "Other words.\n",
	})

	code, stderr := runTool("-program", buildProgram(t, "linux/amd64"), "-out", "texts")

	wantText := `The license texts of the Go libraries in this program.

================================================================================
example.org/other v1.0.0, LICENSE
================================================================================

Other words.

================================================================================
example.org/samea/v2 v2.1.0, LICENSE.md
example.org/sameb v1.0.0, LICENSE
================================================================================

The same words.

Over two lines.

================================================================================
example.org/samea/v2 v2.1.0, NOTICE
================================================================================

  Words with a space before them
`
	if text := writtenTexts(t)["Go-libraries.txt"]; code != 0 || text != wantText {
		t.Errorf("run() = %d, %q and the text %q, want 0 and %q", code, stderr, text, wantText)
	}
}

func TestRunTakesEveryFileWithALicenseWordInItsName(t *testing.T) {
	licenseNames := []string{
		"COPYRIGHT", "Copying.LESSER", "GO-LICENSE", "LICENCE-MIT", "LICENSE", "LICENSE-3RD-PARTY.md", "NOTICE.txt",
		"PATENTS", "ThirdPartyNotices.txt", "UNLICENSE", "license.html",
	}
	otherNames := []string{"README.md", "notice_response.go"}
	libraryFiles := map[string]string{"example.org/library@v1.0.0/COPYING/inner.txt": "A text in a folder.\n"}
	for _, name := range append(otherNames, licenseNames...) {
		libraryFiles["example.org/library@v1.0.0/"+name] = "// This is " + name + ".\n\npackage library\n"
	}
	enterRepository(t, libraryFiles)

	code, stderr := runTool("-program", buildProgram(t, "linux/amd64"), "-out", "texts")

	names := headings(writtenTexts(t)["Go-libraries.txt"], "example.org/library v1.0.0, ")
	if code != 0 || !slices.Equal(names, licenseNames) {
		t.Errorf("run() = %d, %q with the texts of %q, want 0 and %q", code, stderr, names, licenseNames)
	}
}

func TestRunReadsThePlatformAndTheTagsFromTheProgram(t *testing.T) {
	buildConstraints := map[string]string{
		"always": "", "arm64only": "//go:build arm64\n\n", "cgoonly": "//go:build cgo\n\n",
		"darwinonly": "//go:build darwin\n\n", "tagged": "//go:build embedweb\n\n",
	}
	libraryFiles := map[string]string{}
	for library := range buildConstraints {
		libraryFiles["example.org/"+library+"@v1.0.0/LICENSE"] = "The license of " + library + ".\n"
	}
	enterRepository(t, libraryFiles)
	for library, buildConstraint := range buildConstraints {
		writeFile(t, "libraries", "example.org/"+library+"@v1.0.0/library.go", "package library\n")
		writeFile(t, "cmd/program", library+".go",
			buildConstraint+"package main\n\nimport _ \"example.org/"+library+"\"\n")
	}
	t.Setenv("CGO_ENABLED", "1")
	t.Setenv("GOOS", "darwin")
	t.Setenv("GOARCH", "arm64")

	for _, tc := range []struct {
		platform      string
		flags         []string
		wantLibraries []string
	}{
		{platform: "linux/amd64", wantLibraries: []string{"always"}},
		{platform: "darwin/arm64", wantLibraries: []string{"always", "arm64only", "darwinonly"}},
		{platform: "linux/amd64", flags: []string{"-tags=embedweb"}, wantLibraries: []string{"always", "tagged"}},
	} {
		removeAll(t, "texts")

		code, stderr := runTool("-program", buildProgram(t, tc.platform, tc.flags...), "-out", "texts")

		libraries := headings(writtenTexts(t)["Go-libraries.txt"], "example.org/")
		for i, library := range libraries {
			libraries[i] = strings.TrimSuffix(library, " v1.0.0, LICENSE")
		}
		if code != 0 || !slices.Equal(libraries, tc.wantLibraries) {
			t.Errorf("run() of a %s program built with %q = %d, %q with the libraries %q, want 0 and %q", tc.platform,
				tc.flags, code, stderr, libraries, tc.wantLibraries)
		}
	}
}

func TestRunNamesEveryLibraryWithoutALicenseText(t *testing.T) {
	enterRepository(t, map[string]string{
		"example.org/licensed@v1.0.0/licensed.go":             "package licensed\n",
		"example.org/licensed@v1.0.0/LICENSE":                 "A license.\n",
		"example.org/unlicensed@v1.1.0/unlicensed.go":         "package unlicensed\n",
		"example.org/onlyparts@v1.2.0/onlyparts.go":           "package onlyparts\n",
		"example.org/onlyparts@v1.2.0/NOTICE":                 "A notice.\n",
		"example.org/onlyparts@v1.2.0/PATENTS":                "A patent grant.\n",
		"example.org/onlyparts@v1.2.0/THIRD-PARTY-LICENSE":    "The license of code of others in it.\n",
		"example.org/onlyparts@v1.2.0/licensed-parts.txt":     "The names of the parts.\n",
		"example.org/onlyfolder@v1.3.0/license-check/code.go": "package check\n",
		"example.org/onlyfolder@v1.3.0/license-check/LICENSE": "The license of one folder.\n",
		"example.org/blankfile@v1.4.0/blankfile.go":           "package blankfile\n",
		"example.org/blankfile@v1.4.0/LICENSE":                "\n",
	})

	code, stderr := runTool("-program", buildProgram(t, "linux/amd64"), "-out", "texts")

	wantStderr := "licensetool: no license text in the folder of example.org/blankfile v1.4.0, " +
		"example.org/onlyfolder v1.3.0, example.org/onlyparts v1.2.0, example.org/unlicensed v1.1.0\n"
	if code != 1 || stderr != wantStderr {
		t.Errorf("run() = %d, %q, want 1 and %q", code, stderr, wantStderr)
	}
	if _, err := os.Stat("texts"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("licensetool left a folder that lacks texts: %v", err)
	}
}

func TestRunNamesAFileItCannotRead(t *testing.T) {
	for name, tc := range map[string]struct {
		file string
		hide func(t *testing.T, file string)
	}{
		"no license of the admin":          {file: "LICENSES", hide: removeAll},
		"no licenses of the npm packages":  {file: "internal/webui/dist/licenses.txt", hide: removeAll},
		"a closed license of a Go library": {file: "libraries/example.org/library@v1.0.0/LICENSE", hide: forbidReading},
	} {
		t.Run(name, func(t *testing.T) {
			enterRepository(t, map[string]string{
				"example.org/library@v1.0.0/library.go": "package library\n",
				"example.org/library@v1.0.0/LICENSE":    "A license.\n",
			})
			programFile := buildProgram(t, "linux/amd64")
			tc.hide(t, tc.file)

			code, stderr := runTool("-program", programFile, "-out", "texts")

			if code != 1 || !strings.HasPrefix(stderr, "licensetool: open ") || !strings.Contains(stderr, tc.file+": ") {
				t.Errorf("run() = %d, %q, want 1 and %s named", code, stderr, tc.file)
			}
			if _, err := os.Stat("texts"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("licensetool left a folder that lacks texts: %v", err)
			}
		})
	}
}

func TestRunWritesIntoANewFolderOnly(t *testing.T) {
	enterRepository(t, nil)
	writeFile(t, "texts", "GPL-3.0.txt", "An older text.\n")

	code, stderr := runTool("-program", buildProgram(t, "linux/amd64"), "-out", "texts")

	if code != 1 || stderr != "licensetool: mkdir texts: file exists\n" {
		t.Errorf("run() = %d, %q, want 1 and the folder named", code, stderr)
	}
	wantTexts := map[string]string{"GPL-3.0.txt": "An older text.\n"}
	if texts := writtenTexts(t); !maps.Equal(texts, wantTexts) {
		t.Errorf("the folder that was there holds %q, want %q", texts, wantTexts)
	}
}

func TestRunRejectsAProgramItCannotReadOrList(t *testing.T) {
	for name, tc := range map[string]struct {
		breakProgram func(t *testing.T)
		wantStderr   string
	}{
		"no such file": {
			breakProgram: func(t *testing.T) { removeAll(t, "program") },
			wantStderr:   "licensetool: could not read Go build info: open program: no such file or directory\n",
		},
		"a file that is no Go program": {
			breakProgram: func(t *testing.T) { writeFile(t, ".", "program", "#!/bin/sh\n") },
			wantStderr:   "licensetool: could not read Go build info from program: unrecognized file format\n",
		},
		"a program of another repository": {
			breakProgram: func(t *testing.T) { removeAll(t, "cmd/program") },
			wantStderr: "go get example.com/site/program/cmd/program\n" +
				"licensetool: go list of example.com/site/program/cmd/program: exit status 1\n",
		},
		"a machine without Go": {
			breakProgram: func(t *testing.T) { t.Setenv("PATH", t.TempDir()) },
			wantStderr:   "licensetool: exec: \"go\": executable file not found in $PATH\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			enterRepository(t, nil)
			programFile := buildProgram(t, "linux/amd64")
			tc.breakProgram(t)

			code, stderr := runTool("-program", programFile, "-out", "texts")

			if code != 1 || !strings.HasSuffix(stderr, tc.wantStderr) {
				t.Errorf("run() = %d, %q, want 1 and %q", code, stderr, tc.wantStderr)
			}
		})
	}
}

func TestRunShowsItsFlagsWhenMisused(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want int
	}{
		"no flags":        {want: 2},
		"no folder":       {args: []string{"-program", "dist/gophenberg"}, want: 2},
		"no program":      {args: []string{"-out", "dist/LICENSES"}, want: 2},
		"an extra word":   {args: []string{"-program", "dist/gophenberg", "-out", "dist/LICENSES", "now"}, want: 2},
		"an unknown flag": {args: []string{"-platform", "linux/amd64"}, want: 2},
		"a call for help": {args: []string{"-h"}, want: 0},
	} {
		code, stderr := runTool(tc.args...)

		if code != tc.want || !strings.Contains(stderr, "-program file") || !strings.Contains(stderr, "-out folder") {
			t.Errorf("%s: run() = %d, %q, want %d and both flags shown", name, code, stderr, tc.want)
		}
	}
}

func TestMainBinaryNamesAProgramThatIsMissing(t *testing.T) {
	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "licensetool")
	var stderr strings.Builder
	cmd := exec.CommandContext(t.Context(), binary, "-program", "missing", "-out", "texts")
	cmd.Dir, cmd.Env, cmd.Stderr = t.TempDir(), env, &stderr

	_ = cmd.Run()

	wantStderr := "licensetool: could not read Go build info: open missing: no such file or directory\n"
	if code := cmd.ProcessState.ExitCode(); code != 1 || stderr.String() != wantStderr {
		t.Errorf("licensetool = %d, %q, want 1 and %q", code, stderr.String(), wantStderr)
	}
}
