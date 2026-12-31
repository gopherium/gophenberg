// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/wire"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/testdb"
	"github.com/gopherium/gophenberg/sdk"
)

// pluginPausingFeature is the feature a start answers to while one of its plugins fails.
const pluginPausingFeature = "../../test/features/features/plugin-pausing.feature"

// pausingRoute is the public route every compiled plugin of a pausing scenario serves.
const pausingRoute = "/hello"

// pausingScenario is what one plugin pausing scenario keeps beside the operator scenario: its compiled plugins.
type pausingScenario struct {
	*operatorScenario
	plugins map[string]*pausingPlugin
	mu      sync.Mutex
	calls   []string
	posts   map[string]heldPost
}

// pausingPlugin is a compiled plugin of a pausing scenario, failing where the scenario says.
type pausingPlugin struct {
	id             string
	calledAs       string
	scenario       *pausingScenario
	registerErr    error
	booms          map[string]string
	migrationFiles fstest.MapFS
	startErr       error
	typesErr       error
	takes          time.Duration
	stopsTheSite   bool
	noHandler      bool
	roles          []sdk.RoleDeclaration
	types          []string
	routeBooms     map[string]routeBoom
	head           headTagsOf
	listed         []string
	listens        bool
	hearErr        string
	hearPanic      string
	heard          []sdk.ContentChange
}

// migrationFilesPlugin is a pausing plugin that hands the site the migration files the scenario set.
type migrationFilesPlugin struct {
	*pausingPlugin
}

// initializePluginPausing binds the steps of the scenarios where a start pauses a plugin that fails to start.
func initializePluginPausing(scenarioContext *godog.ScenarioContext, s *operatorScenario) {
	scenario := &pausingScenario{operatorScenario: s, plugins: map[string]*pausingPlugin{}, posts: map[string]heldPost{}}
	scenarioContext.Given(`^the compiled plugins "([^"]*)" and "([^"]*)"$`, scenario.compile)
	scenarioContext.Given(`^the Register of "([^"]*)" fails with "([^"]*)"$`, scenario.failRegister)
	scenarioContext.Given(`^the Register of "([^"]*)" answers a plugin that calls itself "([^"]*)"$`, scenario.callItself)
	scenarioContext.Given(
		`^the (Register|Migrations|Roles|DeclareTypes|Routes|PublicPaths|Start) of "([^"]*)" panics with "([^"]*)"$`,
		scenario.panics)
	scenarioContext.Given(`^the Routes of "([^"]*)" answers no handler$`, func(id string) {
		scenario.plugins[id].noHandler = true
	})
	scenarioContext.Given(`^"([^"]*)" ships a migration file that fills the table "([^"]*)", which no file creates$`,
		scenario.shipFileFillingTable)
	scenarioContext.Given(`^the Start of "([^"]*)" fails with "([^"]*)"$`, scenario.failStart)
	scenarioContext.Given(`^the Start of "([^"]*)" takes "([^"]*)"$`, scenario.slowStart)
	scenarioContext.Given(`^the content types of "([^"]*)" fail with "([^"]*)"$`, scenario.failTypes)
	scenarioContext.Given(`^"([^"]*)" declares the role "([^"]*)" with the capability "([^"]*)"$`, scenario.declare)
	scenarioContext.Given(`^"([^"]*)" declares the content type "([^"]*)"$`, scenario.declareType)
	scenarioContext.Given(`^the site served once$`, scenario.serveAndStop)
	scenarioContext.Given(`^an administrator account exists$`, scenario.holdAdministrator)
	scenarioContext.Given(`^the site is told to stop while "([^"]*)" starts$`, scenario.stopWhileStarting)
	scenarioContext.Given(`^the plugin records already hold "([^"]*)" as paused with "([^"]*)"$`, scenario.holdPaused)
	scenarioContext.Given(`^the plugin records already hold "([^"]*)" as (inactive|not installed)$`, scenario.holdIn)
	scenarioContext.When(`^the site serves$`, scenario.serve)
	scenarioContext.When(`^the administrator signs in$`, scenario.signIn)
	scenarioContext.Then(`^the site holds the content type "([^"]*)" from "([^"]*)"$`, scenario.holdsType)
	scenarioContext.Then(`^the mismatch report names no orphan from "([^"]*)"$`, scenario.noOrphanFrom)
	scenarioContext.Then(`^the route of "([^"]*)" answers (\d+)$`, scenario.routeAnswers)
	scenarioContext.Then(`^the plugin records hold "([^"]*)" as (active|inactive|not installed) with no error$`,
		scenario.holdsClean)
	scenarioContext.Then(`^the plugin records hold "([^"]*)" as paused at the step "([^"]*)", its error saying "(.*)"$`,
		scenario.holdsPaused)
	scenarioContext.Then(
		`^the plugin records hold "([^"]*)" as paused at the step "([^"]*)", its whole error reading "(.*)"$`,
		scenario.holdsPausedExactly)
	scenarioContext.Then(`^the plugin records hold no record$`, scenario.holdsNone)
	scenarioContext.Then(`^the plugin records hold no record of "([^"]*)"$`, scenario.holdsNoneOf)
	scenarioContext.Then(`^the site logged that "([^"]*)" is paused at the step "([^"]*)"$`, scenario.stderrHoldsPause)
	scenarioContext.Then(`^the site logged that "([^"]*)" is paused at the step "([^"]*)", its error reading "(.*)"$`,
		scenario.stderrHoldsPauseWithError)
	scenarioContext.Then(`^the (Register|Start) of "([^"]*)" never ran$`, scenario.neverRan)
	scenarioContext.Then(`^the site logged a warning that "([^"]*)" started slower than its budget$`,
		scenario.stderrHoldsSlowStart)
	scenarioContext.Then(`^the site logged no slow start for "([^"]*)"$`, scenario.stderrLacksSlowStart)
	scenarioContext.Then(`^the error names the paused plugin "([^"]*)"$`, scenario.namesPaused)
	scenario.bindEventsExample(scenarioContext)
	scenario.bindRoutePanics(scenarioContext)
	scenario.bindHooks(scenarioContext)
	scenario.bindContentChanges(scenarioContext)
	scenario.bindAutoDraftCleanup(scenarioContext)
	scenario.bindSettings(scenarioContext)
	scenario.bindMigrations(scenarioContext)
}

// compile compiles the plugins first and second into the scenario's binary, in that order.
func (p *pausingScenario) compile(first, second string) {
	for _, id := range []string{first, second} {
		plugin := &pausingPlugin{id: id, scenario: p, booms: map[string]string{}, routeBooms: map[string]routeBoom{}}
		p.plugins[id] = plugin
		p.compiled = append(p.compiled, pluginkit.Registration[sdk.Deps, sdk.Plugin]{ID: id, Register: plugin.register})
	}
}

// callItself makes the Register of the plugin id answer a plugin whose ID is name.
func (p *pausingScenario) callItself(id, name string) {
	p.plugins[id].calledAs = name
}

// failRegister makes the Register of the plugin id answer text as its error.
func (p *pausingScenario) failRegister(id, text string) {
	p.plugins[id].registerErr = errors.New(text)
}

// panics makes the method of the plugin id panic with value.
func (p *pausingScenario) panics(method, id, value string) {
	p.plugins[id].booms[method] = value
}

// shipFileFillingTable has the plugin id list both engines and ship one migration file, which fills table.
func (p *pausingScenario) shipFileFillingTable(id, table string) error {
	p.plugins[id].migrationFiles = fstest.MapFS{
		migrationsFolder + "/shared/00001_fill_table.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\n" + fmt.Sprintf(migrationStatements["fills the table"], table) + "\n"),
		},
	}
	manifests := make([]wire.Manifest, 0, len(p.compiled))
	for _, registration := range p.compiled {
		manifest := wire.Manifest{ID: registration.ID, Name: registration.ID}
		if registration.ID == id {
			manifest.Engines = []string{string(sdk.Postgres), string(sdk.SQLite)}
		}
		manifests = append(manifests, manifest)
	}
	index, err := json.Marshal(manifests)
	p.index = index
	return err
}

// failStart makes the Start of the plugin id answer text as its error.
func (p *pausingScenario) failStart(id, text string) {
	p.plugins[id].startErr = errors.New(text)
}

// slowStart makes the Start of the plugin id last the duration text names.
func (p *pausingScenario) slowStart(id, text string) error {
	took, err := time.ParseDuration(text)
	p.plugins[id].takes = took
	return err
}

// failTypes makes the type declaration of the plugin id answer text as its error.
func (p *pausingScenario) failTypes(id, text string) {
	p.plugins[id].typesErr = errors.New(text)
}

// declare has the plugin id declare the role name carrying the capability.
func (p *pausingScenario) declare(id, name, capability string) {
	held := p.plugins[id]
	held.roles = append(held.roles, sdk.RoleDeclaration{Name: name, Capabilities: []string{capability}})
}

// declareType has the plugin id declare the content type key.
func (p *pausingScenario) declareType(id, key string) {
	held := p.plugins[id]
	held.types = append(held.types, key)
}

// serveAndStop serves the site until it answers, then stops it and waits for a clean end.
func (p *pausingScenario) serveAndStop() error {
	if err := p.serve(); err != nil {
		return err
	}
	p.backgroundSite.cancel()
	if code := <-p.backgroundSite.done; code != 0 {
		return fmt.Errorf("the site stopped with %d and stderr %q, want a clean stop", code, p.backgroundSite.stderr.String())
	}
	return nil
}

// holdAdministrator creates the administrator the scenario signs in as.
func (p *pausingScenario) holdAdministrator() error {
	return p.holdAccount("administrator", adminEmail)
}

// signIn signs the administrator in to the site the scenario serves.
func (p *pausingScenario) signIn() error {
	client, err := adminClientOf(p.backgroundSite.base)
	p.backgroundSite.client = client
	return err
}

// holdsType fails unless the site holds the content type key with the plugin id as its origin.
func (p *pausingScenario) holdsType(ctx context.Context, key, id string) error {
	pool, err := pgxpool.New(ctx, p.env["GOPHENBERG_DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	held, err := content.NewRegistry(postgres.NewTypeStore(pool)).ByKey(ctx, key)
	if err != nil || held.Origin != id {
		return fmt.Errorf("the site holds %s from %q (%v), want it from %s", key, held.Origin, err, id)
	}
	return nil
}

// noOrphanFrom fails unless the mismatch report the administrator reads names no orphan from the plugin id.
func (p *pausingScenario) noOrphanFrom(pluginID string) error {
	response, err := p.backgroundSite.get("/api/definitions/mismatches")
	if err != nil || response.status != http.StatusOK {
		return fmt.Errorf("the mismatch report answered %d (%v), want 200", response.status, err)
	}
	var mismatches definitions.Mismatches
	if err := json.Unmarshal(response.body, &mismatches); err != nil {
		return err
	}
	for _, orphan := range mismatches.Orphans {
		if orphan.Origin == pluginID {
			return fmt.Errorf("the mismatch report names %+v, want no orphan from %s", orphan, pluginID)
		}
	}
	return nil
}

// stopWhileStarting makes the Start of the plugin id tell the site to stop.
func (p *pausingScenario) stopWhileStarting(id string) {
	p.plugins[id].stopsTheSite = true
}

// holdPaused migrates the scenario's database and records the plugin id there as paused with text.
func (p *pausingScenario) holdPaused(ctx context.Context, id, text string) error {
	return p.holdRecord(ctx, pluginkit.PluginRecord{ID: id, State: pluginkit.PluginPaused, LastError: text})
}

// holdIn migrates the scenario's database and records the plugin id there in state.
func (p *pausingScenario) holdIn(ctx context.Context, id, state string) error {
	return p.holdRecord(ctx, pluginkit.PluginRecord{ID: id, State: pluginkit.PluginState(state)})
}

// holdRecord migrates the scenario's database, then stores record in it.
func (p *pausingScenario) holdRecord(ctx context.Context, record pluginkit.PluginRecord) error {
	address := p.env["GOPHENBERG_DATABASE_URL"]
	if err := migrate(ctx, address, testdb.Open(p.t, address)); err != nil {
		return fmt.Errorf("migrating the database: %w", err)
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, "INSERT INTO core.plugins (id, state, last_error) VALUES ($1, $2, $3)",
		record.ID, string(record.State), record.LastError)
	return err
}

// serve serves the site in the background over the compiled plugins until it listens.
func (p *pausingScenario) serve() error {
	p.backgroundSite = startBackgroundSite(p.t, p.env, p.thisBinary())
	return awaitListening(p.backgroundSite)
}

// awaitListening keeps as runningSite's base the address it logs once it listens, failing when its run ends first.
func awaitListening(runningSite *backgroundSite) error {
	deadline := time.Now().Add(siteStartLimit)
	for time.Now().Before(deadline) {
		select {
		case code := <-runningSite.done:
			runningSite.done <- code
			return fmt.Errorf("the site stopped with %d and stderr %q before it listened", code, runningSite.stderr.String())
		case <-time.After(askPause):
		}
		if base, isListening := listeningBaseIn(runningSite.stderr.String()); isListening {
			runningSite.base = base
			return nil
		}
	}
	return fmt.Errorf("the site never logged that it listens within %v", siteStartLimit)
}

// routeAnswers fails unless the route of the plugin id answers status.
func (p *pausingScenario) routeAnswers(id string, status int) error {
	response, err := siteResponseOf(
		p.backgroundSite.client.Get(p.backgroundSite.base + "/api/plugins/" + id + pausingRoute))
	if err != nil || response.status != status {
		return fmt.Errorf("the route of %s answered %d (%v), want %d", id, response.status, err, status)
	}
	return nil
}

// holdsClean fails unless the plugin records hold the plugin id in state with no error.
func (p *pausingScenario) holdsClean(ctx context.Context, id, state string) error {
	return p.holds(ctx, id, func(held pluginkit.PluginRecord) bool {
		return held == pluginkit.PluginRecord{ID: id, State: pluginkit.PluginState(state)}
	}, state+" with no error")
}

// holdsPaused fails unless the plugin records hold the plugin id paused at step with an error carrying text.
func (p *pausingScenario) holdsPaused(ctx context.Context, id, step, text string) error {
	want := pluginkit.PluginRecord{ID: id, State: pluginkit.PluginPaused, Step: pluginkit.Step(step)}
	return p.holds(ctx, id, func(held pluginkit.PluginRecord) bool {
		projected := pluginkit.PluginRecord{ID: held.ID, State: held.State, Step: held.Step}
		return projected == want && strings.Contains(held.LastError, text)
	}, fmt.Sprintf("paused at the step %s for %s", step, text))
}

// holdsPausedExactly fails unless the plugin records hold the plugin id paused at step with text as its whole error.
func (p *pausingScenario) holdsPausedExactly(ctx context.Context, id, step, text string) error {
	want := pluginkit.PluginRecord{ID: id, State: pluginkit.PluginPaused, Step: pluginkit.Step(step), LastError: text}
	return p.holds(ctx, id, func(held pluginkit.PluginRecord) bool {
		return held == want
	}, fmt.Sprintf("%+v", want))
}

// holds fails unless the record of the plugin id passes kept, naming want.
func (p *pausingScenario) holds(
	ctx context.Context, id string, kept func(pluginkit.PluginRecord) bool, want string,
) error {
	records, err := p.records(ctx)
	if err != nil {
		return err
	}
	if held, ok := records[id]; !ok || !kept(held) {
		return fmt.Errorf("the plugin records hold %+v for %s, want it %s", held, id, want)
	}
	return nil
}

// holdsNoneOf fails when the plugin records hold a record of the plugin id.
func (p *pausingScenario) holdsNoneOf(ctx context.Context, id string) error {
	records, err := p.records(ctx)
	if held, ok := records[id]; err != nil || ok {
		return fmt.Errorf("the plugin records hold %+v (%v) for %s, want no record", held, err, id)
	}
	return nil
}

// holdsNone fails unless the plugin records hold no record at all.
func (p *pausingScenario) holdsNone(ctx context.Context) error {
	records, err := p.records(ctx)
	if err != nil || len(records) != 0 {
		return fmt.Errorf("the plugin records hold %+v (%v), want none", records, err)
	}
	return nil
}

// records returns every plugin record the scenario's database holds, on the engine its address picks.
func (p *pausingScenario) records(ctx context.Context) (map[string]pluginkit.PluginRecord, error) {
	address := p.env["GOPHENBERG_DATABASE_URL"]
	if onSQLite(address) {
		return sqliteRecords(ctx, address)
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	return postgres.NewPluginStore(pool).Records(ctx)
}

// sqliteRecords returns every plugin record the SQLite file at address holds, closing its handle after.
func sqliteRecords(ctx context.Context, address string) (map[string]pluginkit.PluginRecord, error) {
	db, err := openDefaultSQLite(address)
	if err != nil {
		return nil, err
	}
	records, err := sqlite.NewPluginStore(db).Records(ctx)
	return records, errors.Join(err, db.Close())
}

// siteStderr returns what the site the scenario served or started wrote to its error stream.
func (p *pausingScenario) siteStderr() string {
	if p.backgroundSite != nil {
		return p.backgroundSite.stderr.String()
	}
	return p.result.Stderr
}

// stderrHoldsPause fails unless the site logged the pause of the plugin id at step.
func (p *pausingScenario) stderrHoldsPause(id, step string) error {
	return p.stderrHolds(fmt.Sprintf("msg=%q plugin=%s step=%s", pausedLine, id, step))
}

// stderrHoldsPauseWithError fails unless the site logged plugin id paused at step with errorText as its whole error.
func (p *pausingScenario) stderrHoldsPauseWithError(id, step, errorText string) error {
	return p.stderrHolds(fmt.Sprintf("msg=%q plugin=%s step=%s error=%q", pausedLine, id, step, errorText))
}

// stderrHoldsSlowStart fails unless the site warned that the plugin id started slower than its budget.
func (p *pausingScenario) stderrHoldsSlowStart(id string) error {
	return p.stderrHolds(fmt.Sprintf("msg=%q plugin=%s", slowStartLine, id))
}

// stderrLacksSlowStart fails when the site warned that the plugin id started slower than its budget.
func (p *pausingScenario) stderrLacksSlowStart(id string) error {
	if line := fmt.Sprintf("msg=%q plugin=%s", slowStartLine, id); strings.Contains(p.siteStderr(), line) {
		return fmt.Errorf("the site logged %q, want no slow start for %s", line, id)
	}
	return nil
}

// stderrHolds fails unless the site's error stream carries line.
func (p *pausingScenario) stderrHolds(line string) error {
	if stderr := p.siteStderr(); !strings.Contains(stderr, line) {
		return fmt.Errorf("the site logged %q, want %q among it", stderr, line)
	}
	return nil
}

// neverRan fails when the step of the plugin id ran.
func (p *pausingScenario) neverRan(step, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(p.calls, step+" "+id) {
		return fmt.Errorf("the %s of %s ran, want it never run", step, id)
	}
	return nil
}

// namesPaused fails unless the error the start ended with names the plugin id as paused.
func (p *pausingScenario) namesPaused(id string) error {
	return p.errorSays("this start paused " + id)
}

// note records that the step of the plugin id ran.
func (p *pausingScenario) note(step, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, step+" "+id)
}

// register notes the call and answers the plugin with the head tags or migration files set, or the failure or panic.
func (pl *pausingPlugin) register(sdk.Deps) (sdk.Plugin, error) {
	pl.scenario.note("Register", pl.id)
	pl.boom("Register")
	if pl.registerErr != nil {
		return nil, pl.registerErr
	}
	if pl.listens {
		return listeningPlugin{pausingPlugin: pl}, nil
	}
	if pl.head != nil {
		return headedPlugin{pausingPlugin: pl}, nil
	}
	if pl.migrationFiles != nil || pl.booms["Migrations"] != "" {
		return migrationFilesPlugin{pausingPlugin: pl}, nil
	}
	return pl, nil
}

// ID returns the id the plugin calls itself, its manifest id unless the scenario set another.
func (pl *pausingPlugin) ID() string {
	return cmp.Or(pl.calledAs, pl.id)
}

// Migrations returns the migration files the scenario set, or panics as it set.
func (pl migrationFilesPlugin) Migrations() fs.FS {
	pl.boom("Migrations")
	return pl.migrationFiles
}

// Start notes the call, then panics, waits, stops the site or fails as the scenario set.
func (pl *pausingPlugin) Start(context.Context) error {
	pl.scenario.note("Start", pl.id)
	pl.boom("Start")
	time.Sleep(pl.takes)
	if pl.stopsTheSite {
		pl.scenario.stopping()
	}
	return pl.startErr
}

// Stop stops nothing.
func (*pausingPlugin) Stop(context.Context) error {
	return nil
}

// Routes answers 200 on the plugin's one route beside the routes set to panic, or answers nothing or panics as set.
func (pl *pausingPlugin) Routes() http.Handler {
	pl.boom("Routes")
	if pl.noHandler {
		return nil
	}
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+pausingRoute, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for path, boom := range pl.routeBooms {
		routes.HandleFunc("GET "+path, boom.serve)
	}
	return routes
}

// PublicPaths opens the plugin's one route and each route set to panic without a session, or panics as set.
func (pl *pausingPlugin) PublicPaths() []string {
	pl.boom("PublicPaths")
	public := []string{pausingRoute}
	for path, boom := range pl.routeBooms {
		if !boom.private {
			public = append(public, path)
		}
	}
	return public
}

// Roles returns the roles the scenario had the plugin declare, or panics as it set.
func (pl *pausingPlugin) Roles() []sdk.RoleDeclaration {
	pl.boom("Roles")
	return pl.roles
}

// DeclareTypes declares the content types the scenario set, or answers the failure or the panic it set.
func (pl *pausingPlugin) DeclareTypes(ctx context.Context, registrar sdk.TypeRegistrar) error {
	pl.boom("DeclareTypes")
	for _, key := range pl.types {
		declared := sdk.TypeDeclaration{
			Key: key, SingularLabel: key, PluralLabel: key + "s", RouteWord: key + "s", PageKind: "single",
		}
		if err := registrar.DeclareType(ctx, declared); err != nil {
			return err
		}
	}
	return pl.typesErr
}

// boom panics with the value the scenario set for method, if any.
func (pl *pausingPlugin) boom(method string) {
	if value := pl.booms[method]; value != "" {
		panic(value)
	}
}

func TestPluginPausing(t *testing.T) {
	t.Parallel()

	runOperatorFeature(t, pluginPausingFeature, postgresOperators())
}
