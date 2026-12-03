// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	// hostOnlyDir is the folder of a plugin whose Go files refer to sdk.HostOnly in each way the rule host-only knows.
	hostOnlyDir = "testdata/host-only"
	// fixHostOnlyText is the fix of a reference to sdk.HostOnly.
	fixHostOnlyText = "Take the fakes the plugin's tests need from sdktest, " +
		"and keep sdk.HostOnly out of every Go file that is not a _test.go file."
	// fixUnreadableGoFileText is the fix of a Go file the kit cannot read.
	fixUnreadableGoFileText = "Make each Go file in the plugin's folder one the Go parser reads, " +
		"or move what is not Go out of the folder."
)

// hostOnlyFinding returns the finding of a reference to sdk.HostOnly at place, a file and a line.
func hostOnlyFinding(place string) Finding {
	return Finding{Rule: "host-only", Problem: place + " refers to sdk.HostOnly", Fix: fixHostOnlyText}
}

// writeFile writes text to the file name in dir, failing t when it cannot.
func writeFile(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
}

func TestEachReferenceToHostOnlyOutsideTheTestFilesIsAFindingWithItsFileAndLine(t *testing.T) {
	t.Parallel()

	findings := hostOnlyFindings(hostOnlyDir)

	want := []Finding{
		hostOnlyFinding("dot.go:9"),
		hostOnlyFinding("fake.go:9"),
		hostOnlyFinding("renamed.go:9"),
		hostOnlyFinding("renamed.go:13"),
	}
	if !slices.Equal(findings, want) {
		t.Errorf("hostOnlyFindings(%q) = %v, want %v", hostOnlyDir, findings, want)
	}
}

func TestTwoReferencesToHostOnlyOnOneLineAreOneFinding(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "seal.go", "package events\n\nimport . \"github.com/gopherium/gophenberg/sdk\"\n\n"+
		"type fake struct{ HostOnly }\n\nvar seals = []HostOnly{HostOnly{}}\n")

	findings := hostOnlyFindings(dir)

	if want := []Finding{hostOnlyFinding("seal.go:5"), hostOnlyFinding("seal.go:7")}; !slices.Equal(findings, want) {
		t.Errorf("hostOnlyFindings() = %v, want %v", findings, want)
	}
}

func TestALocalNameThatHidesTheSDKOrHostOnlyIsNotAFinding(t *testing.T) {
	t.Parallel()

	fileStartImportingSDK := "package events\n\nimport \"github.com/gopherium/gophenberg/sdk\"\n\n" +
		"type plugin struct{ settings sdk.Settings }\n\n"
	tests := []struct {
		name string
		text string
	}{
		{
			name: "a parameter named sdk",
			text: fileStartImportingSDK + "func label(sdk struct{ HostOnly string }) string { return sdk.HostOnly }\n",
		},
		{
			name: "a local variable named sdk",
			text: fileStartImportingSDK + "func label() string {\n\tsdk := struct{ HostOnly string }{HostOnly: \"seat\"}\n" +
				"\treturn sdk.HostOnly\n}\n",
		},
		{
			name: "a range variable named sdk",
			text: fileStartImportingSDK + "func labels(rows []struct{ HostOnly string }) []string {\n" +
				"\tvar names []string\n" +
				"\tfor _, sdk := range rows {\n\t\tnames = append(names, sdk.HostOnly)\n\t}\n\treturn names\n}\n",
		},
		{
			name: "a local variable named HostOnly in a file that dot imports the SDK",
			text: "package events\n\nimport . \"github.com/gopherium/gophenberg/sdk\"\n\n" +
				"type plugin struct{ settings Settings }\n\n" +
				"func label() string {\n\tHostOnly := \"seat\"\n\treturn HostOnly\n}\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			writeFile(t, dir, "label.go", test.text)

			if findings := hostOnlyFindings(dir); len(findings) != 0 {
				t.Errorf("hostOnlyFindings(%s) = %v, want none", test.name, findings)
			}
		})
	}
}

func TestAReferenceInCodeGoTypesCannotCheckAloneIsAFinding(t *testing.T) {
	t.Parallel()

	fileStartImportingSDK := "package events\n\nimport \"github.com/gopherium/gophenberg/sdk\"\n\n"
	fileStartDotImportingSDK := "package events\n\nimport . \"github.com/gopherium/gophenberg/sdk\"\n\n"
	fileStartImportingAtomicAndDotSDK := "package events\n\nimport (\n\t\"sync/atomic\"\n\n" +
		"\t. \"github.com/gopherium/gophenberg/sdk\"\n)\n\n"
	tests := []struct {
		name string
		text string
		want []Finding
	}{
		{
			name: "a type assertion on a field of an SDK type",
			text: fileStartImportingSDK + "func isSite(deps sdk.Deps) bool {\n" +
				"\t_, isSeal := deps.DB.(sdk.HostOnly)\n\treturn isSeal\n}\n",
			want: []Finding{hostOnlyFinding("label.go:6")},
		},
		{
			name: "a type argument of a generic type of another package",
			text: "package events\n\nimport (\n\t\"sync/atomic\"\n\n\t\"github.com/gopherium/gophenberg/sdk\"\n)\n\n" +
				"var seal atomic.Pointer[sdk.HostOnly]\n",
			want: []Finding{hostOnlyFinding("label.go:9")},
		},
		{
			name: "a type argument of a generic type of another file",
			text: fileStartImportingSDK + "var seals = list[sdk.HostOnly]{}\n",
			want: []Finding{hostOnlyFinding("label.go:5")},
		},
		{
			name: "a type assertion in a file that dot imports the SDK",
			text: fileStartDotImportingSDK + "func isSite(deps Deps) bool {\n" +
				"\t_, isSeal := deps.DB.(HostOnly)\n\treturn isSeal\n}\n",
			want: []Finding{hostOnlyFinding("label.go:6")},
		},
		{
			name: "a field named HostOnly in a type argument, in a file that dot imports the SDK",
			text: fileStartImportingAtomicAndDotSDK + "var seat atomic.Pointer[struct{ HostOnly string }]\n\n" +
				"var settings Settings\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			writeFile(t, dir, "label.go", test.text)

			if findings := hostOnlyFindings(dir); !slices.Equal(findings, test.want) {
				t.Errorf("hostOnlyFindings(%s) = %v, want %v", test.name, findings, test.want)
			}
		})
	}
}

func TestAGoFileOfAnotherPackageHidesNoReferenceInTheOtherFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "gen.go", "//go:build ignore\n\npackage main\n\nfunc main() {}\n")
	writeFile(t, dir, "plugin.go", "package events\n\nimport \"github.com/gopherium/gophenberg/sdk\"\n\n"+
		"type fake struct{ sdk.HostOnly }\n")

	findings := hostOnlyFindings(dir)

	if want := []Finding{hostOnlyFinding("plugin.go:5")}; !slices.Equal(findings, want) {
		t.Errorf("hostOnlyFindings(a folder with a generator of package main) = %v, want %v", findings, want)
	}
}

func TestAnotherImportWhosePathEndsInSDKHidesNoReference(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "plugin.go", "package events\n\nimport (\n\t\"example.com/vendor/sdk\"\n"+
		"\t\"github.com/gopherium/gophenberg/sdk\"\n)\n\n"+
		"type fake struct{ sdk.HostOnly }\n\nvar client = vendorsdk.Client{}\n")

	findings := hostOnlyFindings(dir)

	if want := []Finding{hostOnlyFinding("plugin.go:8")}; !slices.Equal(findings, want) {
		t.Errorf("hostOnlyFindings(a file that imports example.com/vendor/sdk too) = %v, want %v", findings, want)
	}
}

func TestAGoFileThatDoesNotParseIsAFindingNamingWhereItStops(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "broken.go", "package events\n\nvar seats = \n")

	findings := hostOnlyFindings(dir)

	want := []Finding{{
		Rule:    "host-only",
		Problem: "the kit cannot read broken.go as Go: broken.go:3:14: expected operand, found 'EOF'",
		Fix:     fixUnreadableGoFileText,
	}}
	if !slices.Equal(findings, want) {
		t.Errorf("hostOnlyFindings(a folder with a broken file) = %v, want %v", findings, want)
	}
}

func TestAGoFileTheKitCannotOpenIsAFinding(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "gone.go"), filepath.Join(dir, "link.go")); err != nil {
		t.Fatalf("linking link.go to a file that does not exist: %v", err)
	}
	_, openErr := os.ReadFile(filepath.Join(dir, "link.go"))

	findings := hostOnlyFindings(dir)

	want := []Finding{{
		Rule:    "host-only",
		Problem: "the kit cannot read link.go as Go: " + openErr.Error(),
		Fix:     fixUnreadableGoFileText,
	}}
	if !slices.Equal(findings, want) {
		t.Errorf("hostOnlyFindings(a folder with a dangling link) = %v, want %v", findings, want)
	}
}

func TestAGoFileWhoseNameStartsWithAnUnderscoreOrADotIsNotRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "_draft.go", "this text is not Go\n")
	writeFile(t, dir, ".hidden.go", "package events\n\nimport \"github.com/gopherium/gophenberg/sdk\"\n\n"+
		"type fake struct{ sdk.HostOnly }\n")
	if err := os.Symlink(filepath.Join(dir, "gone.go"), filepath.Join(dir, ".#plugin.go")); err != nil {
		t.Fatalf("linking .#plugin.go to a file that does not exist: %v", err)
	}

	if findings := hostOnlyFindings(dir); len(findings) != 0 {
		t.Errorf("hostOnlyFindings(a folder of files go build leaves out) = %v, want none", findings)
	}
}

func TestAFolderTheKitCannotListGivesNoHostOnlyFinding(t *testing.T) {
	t.Parallel()

	if findings := hostOnlyFindings(filepath.Join(t.TempDir(), "missing")); len(findings) != 0 {
		t.Errorf("hostOnlyFindings(a missing folder) = %v, want none, since the rule manifest names the folder", findings)
	}
}

func TestAFolderNamedLikeAGoFileIsNotRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "store.go"), 0o700); err != nil {
		t.Fatalf("making the folder store.go: %v", err)
	}

	if findings := hostOnlyFindings(dir); len(findings) != 0 {
		t.Errorf("hostOnlyFindings(a folder holding the folder store.go) = %v, want none", findings)
	}
}
