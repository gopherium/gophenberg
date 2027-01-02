// SPDX-License-Identifier: Apache-2.0

package pluginstarter_test

import (
	"cmp"
	"encoding/json"
	"go/format"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/pluginkit/wire"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/gopherium/gophenberg/internal/pluginstarter"
)

// longestID is an id of the most bytes the id of a plugin with a table takes.
const longestID = "a-plugin-with-a-name-of-many-words-123"

// createdFiles are the files of a new plugin before go mod tidy adds go.sum.
var createdFiles = []string{
	".gitignore", "LICENSE", "README.md", "go.mod", "migrations/shared/00001_create_notices.sql", "plugin.go",
	"plugin.json", "plugin_test.go",
}

// createdTexts returns the text of each file Create writes for request, by its slash path.
func createdTexts(t *testing.T, request pluginstarter.Request) map[string]string {
	t.Helper()
	folder, err := pluginstarter.Create(t.TempDir(), request)
	if err != nil {
		t.Fatalf("Create(%+v) error = %v", request, err)
	}
	texts := map[string]string{}
	err = filepath.WalkDir(folder, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(file)
		relativeFile, _ := filepath.Rel(folder, file)
		texts[filepath.ToSlash(relativeFile)] = string(text)
		return err
	})
	if err != nil {
		t.Fatalf("reading the new plugin: %v", err)
	}
	return texts
}

// goModOf returns the go.mod in text.
func goModOf(t *testing.T, text []byte) *modfile.File {
	t.Helper()
	goMod, err := modfile.Parse("go.mod", text, nil)
	if err != nil {
		t.Fatal(err)
	}
	return goMod
}

// versionsIn returns the version of each module goMod requires, by the module's path.
func versionsIn(goMod *modfile.File) map[string]string {
	versions := map[string]string{}
	for _, require := range goMod.Require {
		versions[require.Mod.Path] = require.Mod.Version
	}
	return versions
}

func TestANewPluginHasTheNamesOfItsIDInEveryFile(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		request                                 pluginstarter.Request
		wantModule, wantPackage, wantName       string
		wantTable, wantVariable, wantFirstTitle string
	}{
		"one word": {pluginstarter.Request{ID: "hello"}, "example.com/hello", "hello", "Hello",
			"plugin_hello__notices", "GOPHENBERG_PLUGIN_HELLO__SHOWN_NOTICES", "# Hello\n"},
		"two words": {pluginstarter.Request{ID: "events-pro"}, "example.com/events-pro", "eventspro", "Events pro",
			"plugin_events_pro__notices", "GOPHENBERG_PLUGIN_EVENTS_PRO__SHOWN_NOTICES", "# Events pro\n"},
		"the longest id": {pluginstarter.Request{ID: longestID}, "example.com/" + longestID,
			"apluginwithanameofmanywords123", "A plugin with a name of many words 123",
			"plugin_a_plugin_with_a_name_of_many_words_123__notices",
			"GOPHENBERG_PLUGIN_A_PLUGIN_WITH_A_NAME_OF_MANY_WORDS_123__SHOWN_NOTICES",
			"# A plugin with a name of many words 123\n"},
		"names of its own": {
			pluginstarter.Request{ID: "hello", ModulePath: "github.com/maria/hello", Name: ` The "Café" & \o/ `},
			"github.com/maria/hello", "hello", `The "Café" & \o/`,
			"plugin_hello__notices", "GOPHENBERG_PLUGIN_HELLO__SHOWN_NOTICES", `# The "Café" & \\o/` + "\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			texts := createdTexts(t, tc.request)

			if got := slices.Sorted(maps.Keys(texts)); !slices.Equal(got, createdFiles) {
				t.Fatalf("Create() writes the files %q, want %q", got, createdFiles)
			}
			var manifest wire.Manifest
			if err := json.Unmarshal([]byte(texts["plugin.json"]), &manifest); err != nil {
				t.Fatalf("plugin.json is no JSON: %v, holding\n%s", err, texts["plugin.json"])
			}
			if manifest.ID != tc.request.ID || manifest.Name != tc.wantName || manifest.Backend != tc.wantModule {
				t.Errorf("plugin.json names %q, %q and %q, want %q, %q and %q", manifest.ID, manifest.Name,
					manifest.Backend, tc.request.ID, tc.wantName, tc.wantModule)
			}
			if got := goModOf(t, []byte(texts["go.mod"])).Module.Mod.Path; got != tc.wantModule {
				t.Errorf("go.mod names the module %q, want %q", got, tc.wantModule)
			}
			for file, want := range map[string]string{
				"plugin.go":      "\npackage " + tc.wantPackage + "\n",
				"plugin_test.go": "package " + tc.wantPackage + "\n",
				"migrations/shared/00001_create_notices.sql": "CREATE TABLE " + tc.wantTable + " (",
				"README.md":  tc.wantVariable,
				".gitignore": ".env\n",
			} {
				if !strings.Contains(texts[file], want) {
					t.Errorf("%s does not hold %q:\n%s", file, want, texts[file])
				}
			}
			if !strings.HasPrefix(texts["README.md"], tc.wantFirstTitle) {
				t.Errorf("README.md does not start with %q", tc.wantFirstTitle)
			}
			if !strings.Contains(texts["plugin.go"], `pluginID = "`+tc.request.ID+`"`) {
				t.Errorf("plugin.go does not name the id %s", tc.request.ID)
			}
		})
	}
}

func TestANewPluginHoldsNoNameOfTheStarterAndIsFormatted(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"hello", "events-pro", longestID} {
		for file, text := range createdTexts(t, pluginstarter.Request{ID: id}) {
			for _, starterName := range []string{
				"notice-board", "notice_board", "NOTICE_BOARD", "noticeboard", "Notice board", "pluginstarter",
			} {
				if strings.Contains(text, starterName) {
					t.Errorf("%s of the plugin %s still holds %q", file, id, starterName)
				}
			}
			if file != "LICENSE" && strings.TrimSpace(text) != strings.TrimSuffix(text, "\n") {
				t.Errorf("%s of the plugin %s starts with a blank line or ends without one line break", file, id)
			}
			if !strings.HasSuffix(file, ".go") {
				continue
			}
			formattedText, err := format.Source([]byte(text))
			if err != nil || string(formattedText) != text {
				t.Errorf("%s of the plugin %s is not formatted (%v):\n%s", file, id, err, text)
			}
		}
	}
}

func TestANewPluginHasTheLicenseOfGophenberg(t *testing.T) {
	t.Parallel()

	licenseText, err := os.ReadFile(filepath.Join("..", "..", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	commentMarks := map[string]string{".go": "//", ".sql": "--"}

	texts := createdTexts(t, pluginstarter.Request{ID: "hello"})

	if texts["LICENSE"] != string(licenseText) {
		t.Errorf("LICENSE of the plugin is not the LICENSE of Gophenberg, but\n%s", texts["LICENSE"])
	}
	for file, text := range texts {
		commentMark, isCode := commentMarks[filepath.Ext(file)]
		if isCode && !strings.HasPrefix(text, commentMark+" SPDX-License-Identifier: Apache-2.0\n\n") {
			t.Errorf("%s starts with %.60q, want its license", file, text)
		}
	}
	if want := "\n\n## License\n\n[Apache-2.0](LICENSE)\n"; !strings.HasSuffix(texts["README.md"], want) {
		t.Errorf("README.md does not end with %q:\n%s", want, texts["README.md"])
	}
}

func TestANewPluginTakesTheSDKThisProgramIsBuiltWith(t *testing.T) {
	t.Parallel()

	const sdkPath, kitPath = "github.com/gopherium/gophenberg/sdk", "github.com/gopherium/gophenberg/sdk/sdktest"
	rootText, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	kitText, err := os.ReadFile(filepath.Join("..", "..", "sdk", "sdktest", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := goModOf(t, []byte(createdTexts(t, pluginstarter.Request{ID: "hello"})["go.mod"]))
	versions := versionsIn(goMod)

	if want := versionsIn(goModOf(t, rootText))[sdkPath]; versions[sdkPath] != want {
		t.Errorf("a new plugin requires the SDK at %s, want %s as in the go.mod of Gophenberg", versions[sdkPath], want)
	}
	if want := goModOf(t, kitText).Go.Version; goMod.Go.Version != want {
		t.Errorf("a new plugin names Go %s, want %s as in the go.mod of the test kit", goMod.Go.Version, want)
	}
	sdkCommit, _ := module.PseudoVersionRev(versions[sdkPath])
	kitCommit, _ := module.PseudoVersionRev(versions[kitPath])
	if sdkCommit != kitCommit || versions[kitPath] == "" {
		t.Errorf("a new plugin requires the SDK at %s and the test kit at %s, want both from one commit or both released",
			versions[sdkPath], versions[kitPath])
	}
}

// checkRejection fails the test unless Create rejects request with an error that holds want, and writes nothing.
func checkRejection(t *testing.T, request pluginstarter.Request, want string) {
	t.Helper()
	parentFolder := t.TempDir()

	_, err := pluginstarter.Create(parentFolder, request)

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("Create(%+v) error = %v, want one that holds %q", request, err, want)
	}
	if entries, _ := os.ReadDir(parentFolder); len(entries) != 0 {
		t.Errorf("Create(%+v) wrote %v, want nothing", request, entries)
	}
}

func TestCreateRejectsNamesNoSiteWouldRun(t *testing.T) {
	t.Parallel()

	const spelling = "must be lowercase letters and digits, in words joined by one hyphen, starting with a letter"
	tests := map[string]struct {
		request pluginstarter.Request
		want    string
	}{
		"no id":             {pluginstarter.Request{}, `the id "" ` + spelling},
		"a capital letter":  {pluginstarter.Request{ID: "Hello"}, `the id "Hello" ` + spelling},
		"an underscore":     {pluginstarter.Request{ID: "events_pro"}, spelling},
		"a digit first":     {pluginstarter.Request{ID: "3d-tour"}, spelling},
		"two hyphens":       {pluginstarter.Request{ID: "events--pro"}, spelling},
		"a hyphen last":     {pluginstarter.Request{ID: "events-"}, spelling},
		"a line break":      {pluginstarter.Request{ID: "events\n"}, spelling},
		"a folder":          {pluginstarter.Request{ID: "../events"}, spelling},
		"one byte too long": {pluginstarter.Request{ID: longestID + "4"}, "has 39 characters, and can have at most 38"},
		"a word of the site": {
			pluginstarter.Request{ID: "serve"}, `id "serve" is reserved, so pick another id`},
		"a word of Go": {pluginstarter.Request{ID: "switch"},
			`id "switch" collides with the generated Go wiring, so pick another id`},
		"a plugin of the program": {
			pluginstarter.Request{ID: "feed", TakenIDs: []string{"feed"}}, "this program has a plugin feed already"},
		"a package named by a word of Go": {
			pluginstarter.Request{ID: "go-to"}, "the id go-to gives the Go package the name goto, which Go keeps for itself"},
		"a package named main": {pluginstarter.Request{ID: "ma-in"}, "the name main, which Go keeps for itself"},
		"a package Go leaves out": {
			pluginstarter.Request{ID: "documentation"}, "the name documentation, which Go keeps for itself"},
		"a name of two lines": {pluginstarter.Request{ID: "hello", Name: "Hello\nthere"},
			`the name "Hello\nthere" must be one line of at most 50 characters`},
		"a name with a line separator": {pluginstarter.Request{ID: "hello", Name: "Hello\u2028there"},
			"must be one line of at most 50 characters"},
		"a name with a paragraph separator": {pluginstarter.Request{ID: "hello", Name: "Hello\u2029there"},
			"must be one line of at most 50 characters"},
		"a long name": {pluginstarter.Request{ID: "hello", Name: strings.Repeat("ñ", 51)},
			"must be one line of at most 50 characters"},
		"a name that is no text": {pluginstarter.Request{ID: "hello", Name: "Hello\xff"},
			"must be one line of at most 50 characters"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkRejection(t, tc.request, tc.want)
		})
	}
}

func TestCreateRejectsModulePathsNoSiteCouldBuild(t *testing.T) {
	t.Parallel()

	const (
		repositoryAdvice = ", so give -module the address of a repository without https://, such as " +
			"github.com/maria/guest-book"
		otherPathAdvice = ", so give another path with -module"
		gitAdvice       = " ends in .git, which Go rejects, so leave .git out"
	)
	tests := map[string]struct{ id, modulePath, want string }{
		"no domain": {modulePath: "hello", want: "missing dot in first path element" + repositoryAdvice},
		"the address of a web page": {modulePath: "https://github.com/maria/hello",
			want: `malformed module path "https://github.com/maria/hello": double slash` + repositoryAdvice},
		"an id that is no part of a path": {
			id: "v1", want: `malformed module path "example.com/v1": invalid version` + repositoryAdvice},
		"an internal package": {modulePath: "example.com/internal/hello",
			want: "example.com/internal/hello has the part internal, which Go keeps for itself" + otherPathAdvice},
		"a vendored package": {
			id: "vendor", want: "example.com/vendor has the part vendor, which Go keeps for itself" + otherPathAdvice},
		"a repository on GitHub with .git": {modulePath: "github.com/maria/hello.git",
			want: "the repository in the module path github.com/maria/hello.git" + gitAdvice},
		"a version 2 on Bitbucket with .git": {modulePath: "bitbucket.org/maria/hello.git/v2",
			want: "the repository in the module path bitbucket.org/maria/hello.git/v2" + gitAdvice},
		"the module of Gophenberg": {modulePath: "github.com/gopherium/gophenberg",
			want: "the module path github.com/gopherium/gophenberg is one of Gophenberg's own" + otherPathAdvice},
		"the module of the SDK": {modulePath: "github.com/gopherium/gophenberg/sdk", want: "is one of Gophenberg's own"},
		"a last part that starts with a hyphen": {modulePath: "example.com/-hello",
			want: "the last part of the module path example.com/-hello starts with -, and Go builds no such package"},
		"a last part that starts with a tilde": {modulePath: "example.com/~hello",
			want: "the last part of the module path example.com/~hello starts with ~, and Go builds no such package"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkRejection(t, pluginstarter.Request{ID: cmp.Or(tc.id, "hello"), ModulePath: tc.modulePath}, tc.want)
		})
	}
}

func TestCreateTakesAnIDThatIsNotTakenAndAnyNameOfOneLine(t *testing.T) {
	t.Parallel()

	for description, name := range map[string]string{
		"50 characters":      strings.Repeat("ñ", 50),
		"a no-break space":   "Opening\u00a0hours",
		"a full-width space": "Opening\u3000hours",
		"a joined emoji":     "Family 👨\u200d👩\u200d👧",
	} {
		request := pluginstarter.Request{ID: "hello", Name: name, TakenIDs: []string{"feed"}}
		texts := createdTexts(t, request)

		var manifest wire.Manifest
		if err := json.Unmarshal([]byte(texts["plugin.json"]), &manifest); err != nil || manifest.Name != name {
			t.Errorf("%s: plugin.json holds the name %q (%v), want %q", description, manifest.Name, err, name)
		}
		if !strings.HasPrefix(texts["README.md"], "# "+name+"\n") {
			t.Errorf("%s: README.md starts with %.60q, want the name", description, texts["README.md"])
		}
	}
}

func TestTheTitleOfTheREADMEIsTheNameWithoutMarkdown(t *testing.T) {
	t.Parallel()

	for name, wantTitle := range map[string]string{
		"#":                  `# \#`,
		"C# notes":           `# C\# notes`,
		"*Open* _all_ `day`": "# \\*Open\\* \\_all\\_ \\`day\\`",
		"[Bread](rolls)":     `# \[Bread](rolls)`,
		"<b>Bread</b>":       `# \<b>Bread\</b>`,
		"~~Closed~~":         `# \~\~Closed\~\~`,
		`Salt \& pepper`:     `# Salt \\& pepper`,
		"&copy; Maria":       `# \&copy; Maria`,
		"&#35;":              `# \&#35;`,
		"&_all_;":            `# &\_all\_;`,
		"Bed & breakfast":    "# Bed & breakfast",
	} {
		readme := createdTexts(t, pluginstarter.Request{ID: "hello", Name: name})["README.md"]

		if title, _, _ := strings.Cut(readme, "\n"); title != wantTitle {
			t.Errorf("the README of a plugin called %s starts with %s, want %s", name, title, wantTitle)
		}
	}
}

func TestCreateTakesModulePathsGoCanBuild(t *testing.T) {
	t.Parallel()

	for _, modulePath := range []string{
		"example.com/hello/v2", "gopkg.in/hello.v1", "git.sr.ht/~maria/hello", "github.com/Maria/hello-",
		"github.com/gopherium/gophenberg-hello", "github.com/my-internal/vendor-list", "github.com/maria/hello.github.io",
		"git.example.com/maria/hello.git",
	} {
		goMod := createdTexts(t, pluginstarter.Request{ID: "hello", ModulePath: modulePath})["go.mod"]

		if got := goModOf(t, []byte(goMod)).Module.Mod.Path; got != modulePath {
			t.Errorf("go.mod names the module %q, want %q", got, modulePath)
		}
	}
}

func TestCreateLeavesWhatIsThereAlready(t *testing.T) {
	t.Parallel()

	parentFolder := t.TempDir()
	existingFile := filepath.Join(parentFolder, "hello")
	if err := os.WriteFile(existingFile, []byte("bread\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := pluginstarter.Create(parentFolder, pluginstarter.Request{ID: "hello"})

	if err == nil || err.Error() != existingFile+" is there already, and a new plugin needs a folder of its own" {
		t.Errorf("Create() error = %v, want one that names what is there", err)
	}
	if text, readErr := os.ReadFile(existingFile); readErr != nil || string(text) != "bread\n" {
		t.Errorf("Create() left %q (%v), want the file as it was", text, readErr)
	}
}

func TestCreateNeedsTheParentFolder(t *testing.T) {
	t.Parallel()

	_, err := pluginstarter.Create(filepath.Join(t.TempDir(), "gone"), pluginstarter.Request{ID: "hello"})

	if err == nil || !strings.Contains(err.Error(), "no such file or directory") {
		t.Errorf("Create() error = %v, want the missing folder named", err)
	}
}
