// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// pluginMigrationsFeature is the feature a site answers to while it runs the migration files of its plugins.
	pluginMigrationsFeature = "../../test/features/features/plugin-migrations.feature"
	// pluginMigrationRunLine is the line the site logs for each plugin whose migration files ran.
	pluginMigrationRunLine = "plugin migrations ran"
	// migrationsFolder is the folder at the root of a plugin's migration files.
	migrationsFolder = "migrations"
	// migrationActionPattern matches what a scenario's migration file does and the table it does it to.
	migrationActionPattern = `(creates the table|indexes the titles of|fills the table) "([^"]*)"`
)

// migrationStatements holds the statement of each thing a scenario's migration file does, by the words that say it.
var migrationStatements = map[string]string{
	"creates the table":     "CREATE TABLE %[1]s (title TEXT NOT NULL);",
	"indexes the titles of": "CREATE INDEX %[1]s_title ON %[1]s (title);",
	"fills the table":       "INSERT INTO %[1]s (title) VALUES ('Maria Perez');",
}

// migrationQueries are the yes or no queries the migration steps ask the engine a scenario's site runs on.
type migrationQueries struct {
	tableOrIndexQuery  string
	oneVersionRowQuery string
	versionPrefixQuery string
}

// postgresMigrationQueries are the queries of the migration steps on a PostgreSQL database.
var postgresMigrationQueries = migrationQueries{
	tableOrIndexQuery:  "SELECT to_regclass($1) IS NOT NULL",
	oneVersionRowQuery: "SELECT (SELECT count(*) FROM %s WHERE version_id = $1) = 1",
	versionPrefixQuery: "SELECT EXISTS (SELECT FROM core.plugins WHERE id = $1 AND migration_version LIKE $2)",
}

// sqliteMigrationQueries are the queries of the migration steps on a SQLite file.
var sqliteMigrationQueries = migrationQueries{
	tableOrIndexQuery:  "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE name = ?)",
	oneVersionRowQuery: "SELECT (SELECT count(*) FROM %s WHERE version_id = ?) = 1",
	versionPrefixQuery: "SELECT EXISTS (SELECT 1 FROM core_plugins WHERE id = ? AND migration_version LIKE ?)",
}

// migrationScenario is what one plugin migration scenario keeps beside the pausing scenario: its compiled plugins.
type migrationScenario struct {
	*pausingScenario
	migrationPlugins map[string]*migrationPlugin
}

// migrationPlugin is a compiled plugin of a migration scenario: the engines it lists and the files it ships.
type migrationPlugin struct {
	id               string
	scenario         *migrationScenario
	engines          []string
	files            fstest.MapFS
	hasMigrateMethod bool
	keepsNotes       bool
}

// routePlugin is a plugin under its own name that answers 200 on its one public route.
type routePlugin string

// filesPlugin is a route plugin that hands the site the migration files it ships.
type filesPlugin struct {
	routePlugin
	files fs.FS
}

// migrateMethodPlugin is a files plugin that also has a Migrate method.
type migrateMethodPlugin struct {
	filesPlugin
}

// noteFilesPlugin is a note keeper whose table its migration files create.
type noteFilesPlugin struct {
	*noteKeeper
	files fs.FS
}

// bindMigrations binds the steps of the scenarios where the site runs the migration files of its plugins.
func (p *pausingScenario) bindMigrations(sc *godog.ScenarioContext) {
	scenario := &migrationScenario{pausingScenario: p, migrationPlugins: map[string]*migrationPlugin{}}
	sc.Given(`^the compiled plugin "([^"]*)", which keeps no tables$`, scenario.compileWithNoTables)
	sc.Given(`^the compiled plugin "([^"]*)", which lists both engines$`, scenario.compileListingBothEngines)
	sc.Given(`^"([^"]*)" lists (no engines|only the site's engine|only the other engine)$`, scenario.listEngines)
	sc.Given(`^"([^"]*)" ships the migration file "([^"]*)", which `+migrationActionPattern+
		`( outside a transaction)?$`, scenario.ship)
	sc.Given(`^"([^"]*)" ships the migration file "([^"]*)" in the folder of (the site's|the other) `+
		`engine, which `+migrationActionPattern+`$`, scenario.shipForEngine)
	sc.Given(`^a new release of "([^"]*)" adds the migration file "([^"]*)", which `+
		migrationActionPattern+`$`, scenario.addInNewRelease)
	fileChangePattern := `^the (?:applied )?migration file "([^"]*)" of "([^"]*)" is (?:fixed|changed) so it ` +
		migrationActionPattern + `$`
	sc.Given(fileChangePattern, scenario.changeFile)
	sc.When(fileChangePattern, scenario.changeFile)
	sc.Given(`^the site runs an older build of "([^"]*)", which lacks the migration file "([^"]*)"$`,
		scenario.dropFile)
	sc.Given(`^"([^"]*)" has a Migrate method$`, scenario.addMigrateMethod)
	sc.Given(`^"([^"]*)" keeps its notes in the table its migration file creates$`, scenario.keepNotes)
	sc.Given(`^"([^"]*)" is compiled under the id "([^"]*)"$`, scenario.compileUnderID)
	sc.Then(`^the database holds the (?:table|index) "([^"]*)"$`, scenario.holdsTableOrIndex)
	sc.Then(`^the database holds no (?:table|index) "([^"]*)"$`, scenario.holdsNoTableOrIndex)
	sc.Then(`^the site logged that the migrations of "([^"]*)" ran up to the file (\d+)$`, scenario.stderrHoldsRun)
	sc.Then(`^the site logged no run of the migrations of "([^"]*)"$`, scenario.stderrLacksRun)
	sc.Then(`^the version table of "([^"]*)" holds each of the files (\d+) and (\d+) once$`,
		scenario.versionTableHoldsEachFileOnce)
	sc.Then(`^the record of "([^"]*)" (?:still )?holds the migration version of its files up to (\d+)$`,
		scenario.recordHoldsVersionUpTo)
	sc.Then(`^the plugin records hold "([^"]*)" as paused at the step "migrate", its error naming `+
		`the engine it lists and the engine of the site$`, scenario.recordHoldsEngineRejection)
}

// siteEngine returns the engine the scenario's site runs on, the one its database address picks.
func (m *migrationScenario) siteEngine() sdk.Engine {
	if onSQLite(m.env["GOPHENBERG_DATABASE_URL"]) {
		return sdk.SQLite
	}
	return sdk.Postgres
}

// otherEngine returns the engine the scenario's site does not run on.
func (m *migrationScenario) otherEngine() sdk.Engine {
	if m.siteEngine() == sdk.SQLite {
		return sdk.Postgres
	}
	return sdk.SQLite
}

// queries returns the queries of the migration steps on the engine the scenario's site runs on.
func (m *migrationScenario) queries() migrationQueries {
	if m.siteEngine() == sdk.SQLite {
		return sqliteMigrationQueries
	}
	return postgresMigrationQueries
}

// compile compiles the plugin id into the site with no migration files, listing engines, and writes the index again.
func (m *migrationScenario) compile(id string, engines []string) error {
	plugin := &migrationPlugin{id: id, scenario: m, engines: engines, files: fstest.MapFS{}}
	m.migrationPlugins[id] = plugin
	m.compiled = append(m.compiled, pluginkit.Registration[sdk.Deps, sdk.Plugin]{ID: id, Register: plugin.register})
	return m.writeIndex()
}

// compileWithNoTables compiles the plugin id into the site with no migration files and no engines listed.
func (m *migrationScenario) compileWithNoTables(id string) error {
	return m.compile(id, nil)
}

// compileListingBothEngines compiles the plugin id into the site listing both engines.
func (m *migrationScenario) compileListingBothEngines(id string) error {
	return m.compile(id, []string{string(sdk.Postgres), string(sdk.SQLite)})
}

// writeIndex writes the manifest index of the compiled plugins, in the order they were compiled, with their engines.
func (m *migrationScenario) writeIndex() error {
	manifests := make([]wire.Manifest, 0, len(m.compiled))
	for _, registration := range m.compiled {
		manifests = append(manifests, wire.Manifest{
			ID: registration.ID, Name: registration.ID, Engines: m.migrationPlugins[registration.ID].engines,
		})
	}
	index, err := json.Marshal(manifests)
	m.index = index
	return err
}

// listEngines has the plugin id list the engines engineChoice names, and writes the index again.
func (m *migrationScenario) listEngines(id, engineChoice string) error {
	m.migrationPlugins[id].engines = map[string][]string{
		"no engines":             nil,
		"only the site's engine": {string(m.siteEngine())},
		"only the other engine":  {string(m.otherEngine())},
	}[engineChoice]
	return m.writeIndex()
}

// ship has the plugin id ship the migration file at relativePath doing action to table, marked NO TRANSACTION if asked.
func (m *migrationScenario) ship(id, relativePath, action, table, outsideTransactionWords string) {
	body := "-- +goose Up\n" + fmt.Sprintf(migrationStatements[action], table) + "\n"
	if outsideTransactionWords != "" {
		body = "-- +goose NO TRANSACTION\n" + body
	}
	m.changeFiles(id, func(files fstest.MapFS) {
		files[migrationsFolder+"/"+relativePath] = &fstest.MapFile{Data: []byte(body)}
	})
}

// shipForEngine has the plugin id ship the migration file name in the folder of the engine engineChoice names.
func (m *migrationScenario) shipForEngine(id, name, engineChoice, action, table string) {
	engine := m.siteEngine()
	if engineChoice == "the other" {
		engine = m.otherEngine()
	}
	m.ship(id, string(engine)+"/"+name, action, table, "")
}

// addInNewRelease has a new release of the plugin id add the migration file at relativePath, doing action to table.
func (m *migrationScenario) addInNewRelease(id, relativePath, action, table string) {
	m.ship(id, relativePath, action, table, "")
}

// changeFile has the plugin id ship the migration file at relativePath doing action to table, in place of what it did.
func (m *migrationScenario) changeFile(relativePath, id, action, table string) {
	m.ship(id, relativePath, action, table, "")
}

// dropFile has the plugin id ship no migration file at relativePath, as an older build of it would.
func (m *migrationScenario) dropFile(id, relativePath string) {
	m.changeFiles(id, func(files fstest.MapFS) {
		delete(files, migrationsFolder+"/"+relativePath)
	})
}

// changeFiles hands change a copy of the migration files of the plugin id, which then takes their place.
func (m *migrationScenario) changeFiles(id string, change func(fstest.MapFS)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	plugin := m.migrationPlugins[id]
	files := maps.Clone(plugin.files)
	change(files)
	plugin.files = files
}

// addMigrateMethod gives the plugin id a Migrate method.
func (m *migrationScenario) addMigrateMethod(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.migrationPlugins[id].hasMigrateMethod = true
}

// keepNotes has the plugin id keep notes in the table its migration file creates.
func (m *migrationScenario) keepNotes(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.migrationPlugins[id].keepsNotes = true
}

// compileUnderID compiles the plugin id under newID instead, in its registration, its manifest and its ID.
func (m *migrationScenario) compileUnderID(id, newID string) error {
	plugin := m.migrationPlugins[id]
	m.mu.Lock()
	plugin.id = newID
	m.mu.Unlock()
	delete(m.migrationPlugins, id)
	m.migrationPlugins[newID] = plugin
	m.compiled = slices.Clone(m.compiled)
	for i := range m.compiled {
		if m.compiled[i].ID == id {
			m.compiled[i].ID = newID
		}
	}
	return m.writeIndex()
}

// register answers the plugin as the scenario left it: its files, its Migrate method and its notes when it has them.
func (pl *migrationPlugin) register(deps sdk.Deps) (sdk.Plugin, error) {
	pl.scenario.mu.Lock()
	defer pl.scenario.mu.Unlock()
	basePlugin := routePlugin(pl.id)
	switch {
	case pl.keepsNotes:
		return noteFilesPlugin{noteKeeper: &noteKeeper{id: pl.id, db: deps.DB}, files: pl.files}, nil
	case pl.hasMigrateMethod:
		return migrateMethodPlugin{filesPlugin: filesPlugin{routePlugin: basePlugin, files: pl.files}}, nil
	case len(pl.files) > 0:
		return filesPlugin{routePlugin: basePlugin, files: pl.files}, nil
	}
	return basePlugin, nil
}

// ID returns the plugin's name.
func (r routePlugin) ID() string {
	return string(r)
}

// Start readies nothing.
func (routePlugin) Start(context.Context) error {
	return nil
}

// Stop stops nothing.
func (routePlugin) Stop(context.Context) error {
	return nil
}

// Routes answers 200 on the plugin's one route.
func (routePlugin) Routes() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+pausingRoute, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return routes
}

// PublicPaths opens the plugin's one route without a session.
func (routePlugin) PublicPaths() []string {
	return []string{pausingRoute}
}

// Migrations returns the plugin's migration files, its migrations folder at their root.
func (f filesPlugin) Migrations() fs.FS {
	return f.files
}

// Migrate applies nothing.
func (migrateMethodPlugin) Migrate(context.Context) error {
	return nil
}

// Migrations returns the plugin's migration files, its migrations folder at their root.
func (n noteFilesPlugin) Migrations() fs.FS {
	return n.files
}

// Start readies nothing.
func (noteFilesPlugin) Start(context.Context) error {
	return nil
}

// holdsTableOrIndex fails unless the scenario's database holds a table or an index called name.
func (m *migrationScenario) holdsTableOrIndex(ctx context.Context, name string) error {
	isPresent, err := m.answers(ctx, m.queries().tableOrIndexQuery, name)
	if err != nil || !isPresent {
		return fmt.Errorf("the database holds %s %v (%v), want it there", name, isPresent, err)
	}
	return nil
}

// holdsNoTableOrIndex fails when the scenario's database holds a table or an index called name.
func (m *migrationScenario) holdsNoTableOrIndex(ctx context.Context, name string) error {
	isPresent, err := m.answers(ctx, m.queries().tableOrIndexQuery, name)
	if err != nil || isPresent {
		return fmt.Errorf("the database holds %s %v (%v), want it absent", name, isPresent, err)
	}
	return nil
}

// runLineOf returns the start of the line the site logs when the migration files of the plugin id ran.
func runLineOf(id string) string {
	return fmt.Sprintf("msg=%q plugin=%s version=", pluginMigrationRunLine, id)
}

// stderrHoldsRun fails unless the site logged that the migration files of the plugin id ran up to the file number.
func (m *migrationScenario) stderrHoldsRun(id string, number int) error {
	return m.stderrHolds(fmt.Sprintf("%s%d:", runLineOf(id), number))
}

// stderrLacksRun fails when the site logged that the migration files of the plugin id ran.
func (m *migrationScenario) stderrLacksRun(id string) error {
	if line := runLineOf(id); strings.Contains(m.siteStderr(), line) {
		return fmt.Errorf("the site logged %q, want no run of the migrations of %s", line, id)
	}
	return nil
}

// versionTableOf returns the table that records which migration files of the plugin id ran.
func versionTableOf(id string) string {
	return "plugin_" + strings.ReplaceAll(id, "-", "_") + "__goose_db_version"
}

// versionTableHoldsEachFileOnce fails unless the version table of the plugin id holds the two file numbers once each.
func (m *migrationScenario) versionTableHoldsEachFileOnce(
	ctx context.Context, id string, firstNumber, secondNumber int,
) error {
	query := fmt.Sprintf(m.queries().oneVersionRowQuery, versionTableOf(id))
	for _, number := range []int{firstNumber, secondNumber} {
		isOneRow, err := m.answers(ctx, query, number)
		if err != nil || !isOneRow {
			return fmt.Errorf("the version table of %s holds the file %d once %v (%v), want it once", id, number,
				isOneRow, err)
		}
	}
	return nil
}

// recordHoldsVersionUpTo fails unless the record of the plugin id holds the migration version of its files to number.
func (m *migrationScenario) recordHoldsVersionUpTo(ctx context.Context, id string, number int) error {
	isRecorded, err := m.answers(ctx, m.queries().versionPrefixQuery, id, fmt.Sprintf("%d:%%", number))
	if err != nil || !isRecorded {
		return fmt.Errorf("the record of %s holds the migration version of its files up to %d %v (%v), want it to",
			id, number, isRecorded, err)
	}
	return nil
}

// recordHoldsEngineRejection fails unless the record of the plugin id is paused at migrate, naming both engines.
func (m *migrationScenario) recordHoldsEngineRejection(ctx context.Context, id string) error {
	engineRejection := fmt.Sprintf("lists the engines %s, but this site runs on %s", m.otherEngine(), m.siteEngine())
	return m.holdsPaused(ctx, id, string(pluginkit.StepMigrate), engineRejection)
}

func TestPluginMigrations(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runOperatorFeature(t, pluginMigrationsFeature, engine)
		})
	}
}
