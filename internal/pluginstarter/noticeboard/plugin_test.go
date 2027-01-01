// SPDX-License-Identifier: Apache-2.0

package noticeboard

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

// createStatementPattern matches a statement that creates a table or an index, capturing its name.
var createStatementPattern = regexp.MustCompile(
	`(?i)CREATE\s+(?:UNIQUE\s+)?(?:TABLE|INDEX)\s+(?:IF\s+NOT\s+EXISTS\s+)?"?(\w+)`)

// newPlugin returns the plugin over the kit's fakes, and the database share that lists the statements it runs.
func newPlugin(t *testing.T) (*plugin, *sdktest.DB) {
	t.Helper()
	db := sdktest.NewDB(sdk.Postgres)
	deps := sdktest.Deps(t, ".")
	deps.DB = db
	p, err := Register(deps)
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return p.(*plugin), db
}

// answerTo returns the plugin's answer to an account with capabilities, or to a visitor at a public address.
func answerTo(p *plugin, method, target, body string, capabilities ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if !slices.Contains(p.PublicPaths(), request.URL.Path) {
		session := sdk.NewSession(sdk.ID{}, "maria@example.com", "Maria Perez", "", capabilities)
		request = request.WithContext(sdk.WithSession(request.Context(), session))
	}
	recorder := httptest.NewRecorder()
	p.Routes().ServeHTTP(recorder, request)
	return recorder
}

// createdNames returns the name of each table and index the migration files create.
func createdNames(t *testing.T) []string {
	t.Helper()
	files, err := fs.Glob(migrationFiles, "migrations/*/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		text, err := migrationFiles.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range createStatementPattern.FindAllStringSubmatch(string(text), -1) {
			names = append(names, match[1])
		}
	}
	return names
}

func TestThePluginKeepsTheRulesOfTheSite(t *testing.T) {
	sdktest.Check(t, ".", Register)
}

func TestTheMigrationFilesKeepTheRulesOfTheEnginesInTheManifest(t *testing.T) {
	p, _ := newPlugin(t)
	text, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Engines []string `json:"engines"`
	}
	if err := json.Unmarshal(text, &manifest); err != nil {
		t.Fatal(err)
	}

	if err := rules.CheckMigrations(p, manifest.Engines); err != nil {
		t.Error(err)
	}
}

func TestEachTableAndIndexHasThePrefixOfThePlugin(t *testing.T) {
	names := createdNames(t)
	prefix := rules.TablePrefix(pluginID)

	if len(names) == 0 {
		t.Error("the migration files create no table")
	}
	for _, name := range names {
		if !strings.HasPrefix(name, prefix) {
			t.Errorf("a migration file creates %s, want a name that starts with %s", name, prefix)
		}
	}
}

func TestOnlyReadingTheNoticesNeedsNoLogin(t *testing.T) {
	p, _ := newPlugin(t)

	if got, want := p.PublicPaths(), []string{"/notices"}; !slices.Equal(got, want) {
		t.Errorf("PublicPaths() = %q, want %q", got, want)
	}
}

func TestABoardWithNoNoticeIsAnEmptyList(t *testing.T) {
	p, _ := newPlugin(t)

	answer := answerTo(p, http.MethodGet, "/notices", "")

	if got := strings.TrimSpace(answer.Body.String()); answer.Code != http.StatusOK || got != "[]" {
		t.Errorf("GET /notices = %d and %q, want 200 and []", answer.Code, got)
	}
}

func TestAnAccountWithTheCapabilityWritesANotice(t *testing.T) {
	p, db := newPlugin(t)

	answer := answerTo(p, http.MethodPost, "/notices/new", `{"message": "The shop opens at nine"}`, writeCapability)

	if answer.Code != http.StatusCreated || len(db.Statements()) != 1 {
		t.Errorf("POST /notices/new = %d after the statements %q, want 201 after one", answer.Code, db.Statements())
	}
}

func TestAnAccountWithoutTheCapabilityWritesNoNotice(t *testing.T) {
	p, db := newPlugin(t)

	answer := answerTo(p, http.MethodPost, "/notices/new", `{"message": "The shop opens at nine"}`)

	if answer.Code != http.StatusForbidden || len(db.Statements()) != 0 {
		t.Errorf("POST /notices/new = %d after the statements %q, want 403 after none", answer.Code, db.Statements())
	}
}

func TestANoticeThatIsNotOneLineIsRejected(t *testing.T) {
	bodies := map[string]string{
		"no JSON":             "The shop opens at nine",
		"text after the JSON": `{"message": "The shop opens at nine"} and closes at six`,
		"no message":          `{}`,
		"only spaces":         `{"message": "   "}`,
		"two lines":           `{"message": "The shop\nopens at nine"}`,
		"a line separator":    `{"message": "The shop\u2028opens at nine"}`,
		"a long message":      `{"message": "` + strings.Repeat("a", 281) + `"}`,
		"a long body":         `{"message": "Open", "more": "` + strings.Repeat("a", maxBodyBytes) + `"}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			p, db := newPlugin(t)

			answer := answerTo(p, http.MethodPost, "/notices/new", body, writeCapability)

			if answer.Code != http.StatusBadRequest || len(db.Statements()) != 0 {
				t.Errorf("POST /notices/new = %d after the statements %q, want 400 after none", answer.Code, db.Statements())
			}
		})
	}
}
