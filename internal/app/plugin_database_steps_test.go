// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/sdk"
)

// pluginDatabaseFeature is the feature a plugin keeping its own rows in the site's database answers to.
const pluginDatabaseFeature = "../../test/features/features/plugin-database.feature"

const (
	// notesRoute is the public route a note keeper lists its notes on and adds a note on.
	notesRoute = "/items"
	// rollbackNotesRoute is the public route a note keeper adds a note on in a transaction it rolls back.
	rollbackNotesRoute = "/items/rollback"
)

// pluginDatabaseScenario is what one plugin database scenario keeps beside the operator scenario.
type pluginDatabaseScenario struct {
	*operatorScenario
}

// noteKeeper is a compiled plugin that keeps notes in a table of its own through the share the site lends it.
type noteKeeper struct {
	id string
	db sdk.DB
}

// initializePluginDatabase binds the steps of the scenarios where a plugin keeps its own rows in the site's database.
func initializePluginDatabase(scenarioContext *godog.ScenarioContext, s *operatorScenario) {
	scenario := &pluginDatabaseScenario{operatorScenario: s}
	scenarioContext.Given(`^the compiled plugin "([^"]*)", which keeps its notes in the site's database$`,
		scenario.compileNoteKeeper)
	scenarioContext.When(`^a visitor adds the note "([^"]*)" through the route of "([^"]*)"$`, scenario.addNote)
	scenarioContext.When(
		`^a visitor adds the note "([^"]*)" through the route of "([^"]*)" in a transaction the plugin rolls back$`,
		scenario.addNoteAndRollBack)
	scenarioContext.Then(`^the route of "([^"]*)" lists the note "([^"]*)" alone$`, scenario.listsOnlyNote)
	scenarioContext.Then(`^the route of "([^"]*)" lists no note$`, scenario.listsNoNote)
	scenarioContext.Then(`^the site's database holds (\d+) notes? of "([^"]*)"$`, scenario.holdsNotes)
}

// compileNoteKeeper compiles a note keeper under the plugin id into the scenario's binary.
func (d *pluginDatabaseScenario) compileNoteKeeper(id string) {
	notePlugin := &noteKeeper{id: id}
	d.compiled = append(d.compiled, pluginkit.Registration[sdk.Deps, sdk.Plugin]{
		ID: id, Register: func(deps sdk.Deps) (sdk.Plugin, error) {
			notePlugin.db = deps.DB
			return notePlugin, nil
		},
	})
}

// addNote posts note to the route of the plugin id that adds it, failing unless the route answers 204.
func (d *pluginDatabaseScenario) addNote(note, id string) error {
	return d.postNote(id, notesRoute, note)
}

// addNoteAndRollBack posts note to the route of the plugin id that adds it in a transaction and rolls back.
func (d *pluginDatabaseScenario) addNoteAndRollBack(note, id string) error {
	return d.postNote(id, rollbackNotesRoute, note)
}

// postNote posts note to the route path of the plugin id, failing unless it answers 204.
func (d *pluginDatabaseScenario) postNote(id, path, note string) error {
	response, err := siteResponseOf(d.backgroundSite.client.Post(
		d.backgroundSite.base+"/api/plugins/"+id+path, "text/plain", strings.NewReader(note)))
	if err != nil || response.status != http.StatusNoContent {
		return fmt.Errorf("the route %s of %s answered %d and %q (%v), want 204, the site logging %q", path, id,
			response.status, response.body, err, d.backgroundSite.stderr.String())
	}
	return nil
}

// listsOnlyNote fails unless the route of the plugin id lists note and nothing else.
func (d *pluginDatabaseScenario) listsOnlyNote(id, note string) error {
	notes, err := d.routeNotes(id)
	if err != nil || !slices.Equal(notes, []string{note}) {
		return fmt.Errorf("the route of %s lists %q (%v), want %q alone", id, notes, err, note)
	}
	return nil
}

// listsNoNote fails unless the route of the plugin id lists no note.
func (d *pluginDatabaseScenario) listsNoNote(id string) error {
	notes, err := d.routeNotes(id)
	if err != nil || len(notes) != 0 {
		return fmt.Errorf("the route of %s lists %q (%v), want no note", id, notes, err)
	}
	return nil
}

// routeNotes returns the notes the route of the plugin id lists.
func (d *pluginDatabaseScenario) routeNotes(id string) ([]string, error) {
	response, err := siteResponseOf(d.backgroundSite.client.Get(
		d.backgroundSite.base + "/api/plugins/" + id + notesRoute))
	if err != nil {
		return nil, err
	}
	if response.status != http.StatusOK {
		return nil, fmt.Errorf("the route answered %d and %q, want 200", response.status, response.body)
	}
	var notes []string
	err = json.Unmarshal(response.body, &notes)
	return notes, err
}

// holdsNotes fails unless the site's database holds count notes in the table of the plugin id.
func (d *pluginDatabaseScenario) holdsNotes(ctx context.Context, count int, id string) error {
	query := fmt.Sprintf("SELECT (SELECT count(*) FROM %s) = %d", notesTableOf(id), count)
	holdsCount, err := d.answers(ctx, query)
	if err != nil || !holdsCount {
		return fmt.Errorf("the site's database holds %d notes of %s: %v (%v), want true", count, id, holdsCount, err)
	}
	return nil
}

// notesTableOf returns the name of the table the note keeper under the plugin id keeps its notes in.
func notesTableOf(id string) string {
	return "plugin_" + id + "__items"
}

// ID returns the plugin's identifier.
func (k *noteKeeper) ID() string {
	return k.id
}

// Start creates the plugin's table of notes unless it exists.
func (k *noteKeeper) Start(ctx context.Context) error {
	_, err := k.db.Exec(ctx, "CREATE TABLE IF NOT EXISTS "+notesTableOf(k.id)+" (title text NOT NULL)")
	return err
}

// Stop stops nothing.
func (*noteKeeper) Stop(context.Context) error {
	return nil
}

// Routes lists the notes, adds a note, and adds a note in a transaction it rolls back.
func (k *noteKeeper) Routes() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+notesRoute, k.listNotes)
	routes.HandleFunc("POST "+notesRoute, k.insertNote)
	routes.HandleFunc("POST "+rollbackNotesRoute, k.insertNoteAndRollBack)
	return routes
}

// PublicPaths opens every route of the plugin without a session.
func (*noteKeeper) PublicPaths() []string {
	return []string{notesRoute, rollbackNotesRoute}
}

// listNotes answers every note the plugin keeps as a JSON list, in order.
func (k *noteKeeper) listNotes(w http.ResponseWriter, r *http.Request) {
	notes, err := k.notes(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(notes)
}

// notes returns the title of every note the plugin keeps, in order.
func (k *noteKeeper) notes(ctx context.Context) ([]string, error) {
	rows, err := k.db.Query(ctx, "SELECT title FROM "+notesTableOf(k.id)+" ORDER BY title")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	notes := []string{}
	for rows.Next() {
		var note string
		if err := rows.Scan(&note); err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

// insertNote adds the request's body as a note, answering 204, or 500 with the error.
func (k *noteKeeper) insertNote(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err == nil {
		_, err = k.db.Exec(r.Context(), "INSERT INTO "+notesTableOf(k.id)+" (title) VALUES ($1)", string(body))
	}
	writeNoContentOrError(w, err)
}

// insertNoteAndRollBack adds the request's body as a note in a transaction, sees it there, then rolls back.
func (k *noteKeeper) insertNoteAndRollBack(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeNoContentOrError(w, err)
		return
	}
	tx, err := k.db.Begin(r.Context())
	if err != nil {
		writeNoContentOrError(w, err)
		return
	}
	writeNoContentOrError(w, errors.Join(insertAndCountOne(r.Context(), tx, notesTableOf(k.id), string(body)),
		tx.Rollback()))
}

// insertAndCountOne adds note to table in tx, failing unless tx then counts exactly one row there.
func insertAndCountOne(ctx context.Context, tx sdk.Tx, table, note string) error {
	if _, err := tx.Exec(ctx, "INSERT INTO "+table+" (title) VALUES ($1)", note); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("the transaction counts %d notes, want the one it added", count)
	}
	return nil
}

// writeNoContentOrError answers 204 when err is nil, else 500 with the error's text.
func writeNoContentOrError(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func TestPluginDatabase(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runOperatorFeature(t, pluginDatabaseFeature, engine)
		})
	}
}
