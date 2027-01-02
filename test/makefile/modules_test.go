// SPDX-License-Identifier: Apache-2.0

package makefile_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// nestedModuleTargets are the make targets that run the tests of the sdk module and of the sdktest module.
var nestedModuleTargets = []string{"test", "test-race", "cover"}

// outerMakeExports are the variables the repository's Makefile exports to every recipe, its test runs among them.
var outerMakeExports = []string{"E2E_ENGINE", "E2E_SQLITE_DIR"}

// moduleRepo returns a directory with the Makefile and the root, sdk and sdktest modules, the sdk test passing or not.
func moduleRepo(t *testing.T, doesSDKPass, hasWorkspaceFile bool) string {
	t.Helper()
	for _, tool := range []string{"make", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH, so the module runs cannot be exercised here", tool)
		}
	}
	root := t.TempDir()
	makefile, err := os.ReadFile(filepath.Join("..", "..", "Makefile"))
	if err != nil {
		t.Fatalf("reading the Makefile: %v", err)
	}
	sdkStatement := `t.Error("the sdk module ran and failed")`
	if doesSDKPass {
		sdkStatement = `t.Log("the sdk module ran")`
	}
	rootModule := "module example.com/site\n\ngo 1.27.1\n\nrequire example.com/site/sdk v0.0.0\n\n" +
		"replace example.com/site/sdk => ./sdk\n"
	sdktestModule := "module example.com/site/sdk/sdktest\n\ngo 1.27.1\n\nrequire example.com/site/sdk v0.0.0\n\n" +
		"replace example.com/site/sdk => ../\n"
	sdktestSource := "package sdktest\n\nimport \"example.com/site/sdk\"\n\nfunc Ready() bool { return sdk.Ready() }\n"
	files := map[string]string{
		"Makefile":                     string(makefile),
		"go.mod":                       rootModule,
		"site_test.go":                 "package site\n\nimport \"testing\"\n\nfunc TestSite(t *testing.T) {}\n",
		"cmd/gophenberg/main.go":       "package main\n\nfunc main() {}\n",
		"cmd/doclint/main.go":          "package main\n\nfunc main() {}\n",
		"cmd/licensetool/main.go":      "package main\n\nfunc main() {}\n",
		"cmd/pluginwire/main.go":       "package main\n\nfunc main() {}\n",
		"cmd/releasetool/main.go":      "package main\n\nfunc main() {}\n",
		"cmd/storetool/main.go":        "package main\n\nfunc main() {}\n",
		"internal/app/app.go":          "package app\n\nfunc Ready() bool { return true }\n",
		"sdk/go.mod":                   "module example.com/site/sdk\n\ngo 1.27.1\n",
		"sdk/sdk.go":                   "package sdk\n\nfunc Ready() bool { return true }\n",
		"sdk/contract_test.go":         moduleTestSource("sdk", sdkStatement),
		"sdk/sdktest/go.mod":           sdktestModule,
		"sdk/sdktest/sdktest.go":       sdktestSource,
		"sdk/sdktest/contract_test.go": moduleTestSource("sdktest", `t.Log("the sdktest module ran")`),
	}
	if hasWorkspaceFile {
		files["go.work"] = "go 1.27.1\n\nuse .\n"
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatalf("making the folder of %s: %v", path, err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}
	return root
}

// moduleTestSource returns a test file of the package that calls Ready and then runs the statement.
func moduleTestSource(packageName, statement string) string {
	return "package " + packageName + "\n\nimport \"testing\"\n\nfunc TestContract(t *testing.T) {\n\tReady()\n\t" +
		statement + "\n}\n"
}

// makeSDKTestModuleFail rewrites the test of the sdktest module in the repository at root to fail.
func makeSDKTestModuleFail(t *testing.T, root string) {
	t.Helper()
	failingTestSource := moduleTestSource("sdktest", `t.Error("the sdktest module ran and failed")`)
	path := filepath.Join(root, "sdk", "sdktest", "contract_test.go")
	if err := os.WriteFile(path, []byte(failingTestSource), 0o644); err != nil {
		t.Fatalf("writing the failing test of the sdktest module: %v", err)
	}
}

// makeIn runs make with args in dir, free of the outer make's flags and exports, and returns what it printed.
func makeIn(t *testing.T, dir string, usesWorkspace bool, args ...string) (string, error) {
	t.Helper()
	gowork := "GOWORK=off"
	if usesWorkspace {
		gowork = "GOWORK="
	}
	command := exec.Command("make", args...)
	command.Dir = dir
	command.Env = append(withoutOuterMakeExports(isolated()), gowork, "GOFLAGS=", "MAKEFLAGS=", "MFLAGS=", "MAKELEVEL=")
	output, err := command.CombinedOutput()
	return string(output), err
}

// withoutOuterMakeExports returns environment without the variables the repository's Makefile exports.
func withoutOuterMakeExports(environment []string) []string {
	return slices.DeleteFunc(environment, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(outerMakeExports, name)
	})
}

// skipWithoutRace skips the test when the target is test-race and the race detector cannot build here.
func skipWithoutRace(t *testing.T, target string) {
	t.Helper()
	if target != "test-race" {
		return
	}
	out, err := exec.Command("go", "env", "CGO_ENABLED", "CC").Output()
	cgo, compiler, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if err != nil || cgo != "1" {
		t.Skipf("cgo is off (%q, %v), so make test-race cannot run here", cgo, err)
	}
	if fields := strings.Fields(compiler); len(fields) == 0 {
		t.Skip("go names no C compiler, so make test-race cannot run here")
	} else if _, err := exec.LookPath(fields[0]); err != nil {
		t.Skipf("the C compiler %s is not on PATH, so make test-race cannot run here", fields[0])
	}
}

// assertMakeRunsPackage fails the test unless each nested module target, with and without go.work, passes the package.
func assertMakeRunsPackage(t *testing.T, packagePath string) {
	t.Helper()
	for _, target := range nestedModuleTargets {
		for _, hasWorkspaceFile := range []bool{false, true} {
			name := target
			if hasWorkspaceFile {
				name += " beside a workspace file"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				skipWithoutRace(t, target)

				out, err := makeIn(t, moduleRepo(t, true, hasWorkspaceFile), hasWorkspaceFile, target)

				if err != nil || !strings.Contains(out, packagePath+"\t") {
					t.Errorf("make %s = %v with output %q, want the tests of %s run and passed", target, err, out, packagePath)
				}
			})
		}
	}
}

// assertCoverProfileHolds fails the test unless make cover puts the lines of the source file in the merged profile.
func assertCoverProfileHolds(t *testing.T, sourcePath string) {
	t.Helper()
	root := moduleRepo(t, true, false)

	out, err := makeIn(t, root, false, "cover")

	profile, readErr := os.ReadFile(filepath.Join(root, ".covdata", "cover.out"))
	if err != nil || readErr != nil || !strings.Contains(string(profile), sourcePath) {
		t.Errorf("make cover = %v, profile %v with output %q, want the lines of %s in the merged profile",
			err, readErr, out, sourcePath)
	}
}

func TestMakeRunsTheSDKModule(t *testing.T) {
	t.Parallel()

	assertMakeRunsPackage(t, "example.com/site/sdk")
}

func TestMakeRunsTheSDKTestModule(t *testing.T) {
	t.Parallel()

	assertMakeRunsPackage(t, "example.com/site/sdk/sdktest")
}

func TestMakeFailsWhenTheSDKModuleFails(t *testing.T) {
	t.Parallel()

	for _, target := range nestedModuleTargets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			skipWithoutRace(t, target)

			out, err := makeIn(t, moduleRepo(t, false, false), false, target)

			if err == nil || !strings.Contains(out, "the sdk module ran and failed") {
				t.Errorf("make %s = %v with output %q, want it to fail on the sdk module's failing test", target, err, out)
			}
		})
	}
}

func TestMakeFailsWhenTheSDKTestModuleFails(t *testing.T) {
	t.Parallel()

	for _, target := range nestedModuleTargets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			skipWithoutRace(t, target)
			root := moduleRepo(t, true, false)
			makeSDKTestModuleFail(t, root)

			out, err := makeIn(t, root, false, target)

			if err == nil || !strings.Contains(out, "the sdktest module ran and failed") {
				t.Errorf("make %s = %v with output %q, want it to fail on the sdktest module's failing test",
					target, err, out)
			}
		})
	}
}

func TestMakeCoverCountsTheSDKModule(t *testing.T) {
	t.Parallel()

	assertCoverProfileHolds(t, "example.com/site/sdk/sdk.go")
}

func TestMakeCoverCountsTheSDKTestModule(t *testing.T) {
	t.Parallel()

	assertCoverProfileHolds(t, "example.com/site/sdk/sdktest/sdktest.go")
}
