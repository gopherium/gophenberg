// SPDX-License-Identifier: Apache-2.0

package makefile_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// coverAppPackages are the packages make cover-app tests in place of make cover.
var coverAppPackages = []string{"cmd/gophenberg", "cmd/gophenberg-examples", "internal/app", "test/features"}

// programTestSource is the test file of internal/app, which also runs the coverage binary of each program.
const programTestSource = `package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProgram(t *testing.T) {
	Ready()
	for _, name := range []string{"gophenberg", "gophenberg-examples"} {
		program := exec.Command(filepath.Join(os.Getenv("GOPHENBERG_COVER_BINDIR"), name))
		program.Env = append(os.Environ(), "GOCOVERDIR="+os.Getenv("GOPHENBERG_COVER_GOCOVERDIR"))
		if err := program.Run(); err != nil {
			t.Fatalf("running the program %s: %v", name, err)
		}
	}
	VERDICT
}
`

// programMainSource is the program's main file, which runs code no test calls.
const programMainSource = `package main

import "example.com/site/internal/app"

func main() { app.Run() }
`

// verdictTestSource returns a test file for the package whose only test holds the verdict placeholder.
func verdictTestSource(packageName, testName string) string {
	return "package " + packageName + "\n\nimport \"testing\"\n\nfunc " + testName + "(t *testing.T) {\n\tVERDICT\n}\n"
}

// writeFiles writes each file under root, at its path from root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatalf("making the folder of %s: %v", path, err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}
}

// appRepo returns a module repo with a test that passes or fails in each cover-app package, and mains no test calls.
func appRepo(t *testing.T, appTestsPass bool) string {
	t.Helper()
	root := moduleRepo(t, true, false)
	files := map[string]string{
		"cmd/gophenberg/main.go":               programMainSource,
		"cmd/gophenberg/main_test.go":          verdictTestSource("main", "TestWiring"),
		"cmd/gophenberg-examples/main.go":      programMainSource,
		"cmd/gophenberg-examples/main_test.go": verdictTestSource("main", "TestWiring"),
		"internal/app/run.go":                  "package app\n\nvar hasRun bool\n\nfunc Run() { hasRun = true }\n",
		"internal/app/app_test.go":             programTestSource,
		"test/features/features_test.go":       verdictTestSource("features", "TestFeatures"),
	}
	for path, body := range files {
		verdict := `t.Log("the ` + filepath.Dir(path) + ` package ran")`
		if !appTestsPass {
			verdict = `t.Error("the ` + filepath.Dir(path) + ` package ran and failed")`
		}
		files[path] = strings.ReplaceAll(body, "VERDICT", verdict)
	}
	writeFiles(t, root, files)
	return root
}

// uncoveredBlocks returns the blocks of the profile that no run reached.
func uncoveredBlocks(profile string) []string {
	var blocks []string
	for line := range strings.Lines(profile) {
		if block := strings.TrimSpace(line); strings.HasSuffix(block, " 0") {
			blocks = append(blocks, block)
		}
	}
	return blocks
}

// binaryNames returns the names of the files in the folder under root.
func binaryNames(t *testing.T, root string, folder ...string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(append([]string{root}, folder...)...))
	if err != nil {
		t.Fatalf("reading the folder of the binaries: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// goTestLine returns the line of the dry run that runs go test on the root module, empty when it has none.
func goTestLine(dryRun string) string {
	for line := range strings.Lines(dryRun) {
		if strings.HasPrefix(line, "go test ") {
			return line
		}
	}
	return ""
}

// testedPackages returns the packages a dry run of the target names on its go test line.
func testedPackages(t *testing.T, root, target string) []string {
	t.Helper()
	out, err := makeIn(t, root, false, "-n", target)
	if err != nil {
		t.Fatalf("make -n %s = %v with output %q, want the commands printed", target, err, out)
	}
	return slices.DeleteFunc(strings.Fields(goTestLine(out)), func(word string) bool {
		return !strings.HasPrefix(word, "example.com/site")
	})
}

func TestMakeCoverAppMeasuresTheProgramThroughItsTestsAndItsBinary(t *testing.T) {
	t.Parallel()

	out, profile, err := profileOf(t, appRepo(t, true), "cover-app", ".covdata", "app", "cover.out")

	if err != nil {
		t.Fatalf("make cover-app = %v with output %q, want the cover-app packages in their own profile", err, out)
	}
	for _, sourceFile := range []string{
		"cmd/gophenberg/main.go", "cmd/gophenberg-examples/main.go", "internal/app/app.go", "internal/app/run.go",
	} {
		if !strings.Contains(profile, "example.com/site/"+sourceFile+":") {
			t.Errorf("make cover-app wrote the profile %q, want %s measured", profile, sourceFile)
		}
	}
	if blocks := uncoveredBlocks(profile); len(blocks) != 0 {
		t.Errorf("make cover-app left %v uncovered, want the program's own run counted beside the tests", blocks)
	}
	for _, coverPackage := range []string{
		"example.com/site/sdk", "example.com/site/cmd/doclint",
		"example.com/site/cmd/pluginwire", "example.com/site/cmd/releasetool", "example.com/site/cmd/storetool",
	} {
		if strings.Contains(profile, coverPackage) || strings.Contains(out, coverPackage) {
			t.Errorf("make cover-app measured %s, want only the program and the feature suite", coverPackage)
		}
	}
}

func TestMakeCoverAppFailsWhenATestOfItsPackagesFails(t *testing.T) {
	t.Parallel()

	out, err := makeIn(t, appRepo(t, false), false, "cover-app")

	if err == nil {
		t.Fatalf("make cover-app = %v with output %q, want it to fail on the failing tests", err, out)
	}
	for _, coverAppPackage := range coverAppPackages {
		if !strings.Contains(out, "the "+coverAppPackage+" package ran and failed") {
			t.Errorf("make cover-app printed %q, want the failing test of %s run", out, coverAppPackage)
		}
	}
}

func TestMakeCoverLeavesTheCoverAppPackagesToTheirOwnJob(t *testing.T) {
	t.Parallel()

	out, profile, err := profileOf(t, appRepo(t, false), "cover", ".covdata", "cover.out")

	if err != nil || !strings.Contains(profile, "example.com/site/sdk/sdk.go") {
		t.Fatalf("make cover = %v with output %q, want it to pass without the failing cover-app tests", err, out)
	}
	for _, coverAppPackage := range coverAppPackages {
		if strings.Contains(profile, "example.com/site/"+coverAppPackage+"/") {
			t.Errorf("make cover measured %s, want it left to make cover-app", coverAppPackage)
		}
	}
}

func TestMakeCoverTargetsPassTheTestFlagsToEveryTestRun(t *testing.T) {
	t.Parallel()

	for target, wantTestRuns := range map[string]int{"cover": 3, "cover-app": 1, "cover-sqlite": 1} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			out, err := makeIn(t, sqliteRepo(t, true), false, "-n", target, "GOTESTFLAGS=-race")

			raceTestRuns := 0
			for line := range strings.Lines(out) {
				if strings.Contains(line, " test -cover ") && strings.Contains(line, " -race ") {
					raceTestRuns++
				}
			}
			if err != nil || raceTestRuns != wantTestRuns {
				t.Errorf("make -n %s GOTESTFLAGS=-race = %v with %d test runs under -race in %q, want %d",
					target, err, raceTestRuns, out, wantTestRuns)
			}
		})
	}
}

func TestMakeCoverAndCoverAppBuildOnlyTheirOwnCoverageBinaries(t *testing.T) {
	t.Parallel()

	root := appRepo(t, true)
	coverOut, coverErr := makeIn(t, root, false, "cover")
	coverBinaries := binaryNames(t, root, ".covdata", "bin")
	coverAppOut, coverAppErr := makeIn(t, root, false, "cover-app")
	coverAppBinaries := binaryNames(t, root, ".covdata", "app", "bin")

	if coverErr != nil || !slices.Equal(coverBinaries, []string{"doclint", "pluginwire", "releasetool", "storetool"}) {
		t.Errorf("make cover = %v and built %v with output %q, want the four tool binaries",
			coverErr, coverBinaries, coverOut)
	}
	if coverAppErr != nil || !slices.Equal(coverAppBinaries, []string{"gophenberg", "gophenberg-examples"}) {
		t.Errorf("make cover-app = %v and built %v with output %q, want only the binaries of the two programs",
			coverAppErr, coverAppBinaries, coverAppOut)
	}
	if strings.Contains(coverOut+coverAppOut, "warning: no packages being built depend on matches") {
		t.Errorf("the builds printed %q, want every -coverpkg pattern to match a package", coverOut+coverAppOut)
	}
}

func TestMakeCoverAndCoverAppSplitEveryBackendPackageBetweenThem(t *testing.T) {
	t.Parallel()

	root := appRepo(t, true)
	writeFiles(t, root, map[string]string{
		"internal/server/server.go":  "package server\n",
		"internal/app/sub/sub.go":    "package sub\n",
		"internal/postgres/pool.go":  "package postgres\n",
		"internal/postgres/db/db.go": "package db\n",
		"internal/sqlite/sqlite.go":  "package sqlite\n",
		"internal/testdb/testdb.go":  "package testdb\n",
	})

	packagesOfCover := testedPackages(t, root, "cover")
	packagesOfCoverApp := testedPackages(t, root, "cover-app")

	wantCoverPackages := []string{
		"example.com/site", "example.com/site/cmd/doclint", "example.com/site/cmd/pluginwire",
		"example.com/site/cmd/releasetool", "example.com/site/cmd/storetool", "example.com/site/internal/app/sub",
		"example.com/site/internal/postgres", "example.com/site/internal/server",
	}
	wantCoverAppPackages := []string{
		"example.com/site/cmd/gophenberg", "example.com/site/cmd/gophenberg-examples", "example.com/site/internal/app",
		"example.com/site/test/features",
	}
	if !slices.Equal(packagesOfCover, wantCoverPackages) {
		t.Errorf("make -n cover tests %v, want %v", packagesOfCover, wantCoverPackages)
	}
	if !slices.Equal(packagesOfCoverApp, wantCoverAppPackages) {
		t.Errorf("make -n cover-app tests %v, want %v", packagesOfCoverApp, wantCoverAppPackages)
	}
}
