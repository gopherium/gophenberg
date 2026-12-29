// SPDX-License-Identifier: Apache-2.0

package devsite_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// notesGoMod is the go.mod of the plugin the scenarios run.
const notesGoMod = `module example.com/PLUGIN

go 1.27

require github.com/gopherium/gophenberg/sdk v0.0.0
`

// notesManifest is the plugin.json of the plugin.
const notesManifest = `{
	"id": "PLUGIN",
	"name": "Notes",
	"backend": "example.com/PLUGIN",
	"engines": ["sqlite"],
	"settings": [{ "key": "title", "type": "text", "default": "Notes", "label": "Title", "help": "The title." }]
}
`

// notesSource is the Go file of the plugin, whose route ROUTE answers ANSWER unless Register fails with FAILURE.
const notesSource = `package notes

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/gopherium/gophenberg/sdk"
)

type plugin struct {
	deps sdk.Deps
}

var routes = map[string]func(p *plugin, w http.ResponseWriter, r *http.Request){
	"GET ROUTE": func(_ *plugin, w http.ResponseWriter, _ *http.Request) {
		var answer string = ANSWER
		_, _ = w.Write([]byte(answer))
	},
}

func Register(deps sdk.Deps) (sdk.Plugin, error) {
	if failure := FAILURE; failure != "" {
		return nil, errors.New(failure)
	}
	return &plugin{deps: deps}, nil
}

func (p *plugin) ID() string {
	return "PLUGIN"
}

func (p *plugin) Start(context.Context) error {
	return nil
}

func (p *plugin) Stop(context.Context) error {
	return nil
}

func (p *plugin) PublicPaths() []string {
	var paths []string
	for _, pattern := range slices.Sorted(maps.Keys(routes)) {
		_, path, _ := strings.Cut(pattern, " ")
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

func (p *plugin) Routes() http.Handler {
	mux := http.NewServeMux()
	for pattern, handle := range routes {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { handle(p, w, r) })
	}
	return mux
}
`

// settingRouteSource is the Go file that adds the route ROUTE, which answers the setting SETTING.
const settingRouteSource = `package notes

import "net/http"

func init() {
	routes["GET ROUTE"] = func(p *plugin, w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(p.deps.Settings.Text("SETTING")))
	}
}
`

// tableSource is the Go file that adds a table of notes and the route /notes, which stores one and answers them all.
const tableSource = `package notes

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
)

//go:embed migrations
var migrationFiles embed.FS

func (p *plugin) Migrations() fs.FS {
	return migrationFiles
}

func init() {
	routes["POST /notes"] = func(p *plugin, w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		_, err := p.deps.DB.Exec(r.Context(), "INSERT INTO plugin_notes__notes (text) VALUES ($1)", string(text))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
	routes["GET /notes"] = func(p *plugin, w http.ResponseWriter, r *http.Request) {
		var texts string
		row := p.deps.DB.QueryRow(r.Context(), "SELECT COALESCE(group_concat(text, char(10)), '') FROM plugin_notes__notes")
		if err := row.Scan(&texts); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		_, _ = w.Write([]byte(texts))
	}
}
`

const (
	// firstMigration is the migration file that creates the table of notes.
	firstMigration = "migrations/sqlite/00001_create_notes.sql"
	// secondMigration is the migration file that adds a column to it.
	secondMigration = "migrations/sqlite/00002_add_column.sql"
	// migrationStart is the first line of every migration file.
	migrationStart = "-- +goose Up\n"
	// createNotes is the statement that creates the table of notes.
	createNotes = "CREATE TABLE plugin_notes__notes (text TEXT NOT NULL);\n"
)

// notesPlugin is the plugin in the author's folder.
type notesPlugin struct {
	folder string
	id     string
	route  string
}

// write writes text into the plugin's file at the slash path name.
func (p notesPlugin) write(name, text string) error {
	file := filepath.Join(p.folder, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(text), 0o644)
}

// writeSource writes the Go file whose route answers the Go expression answer and whose Register fails with failure.
func (p notesPlugin) writeSource(answer, failure string) error {
	return p.write("notes.go", strings.NewReplacer(
		"PLUGIN", p.id, "ROUTE", p.route, "ANSWER", answer, "FAILURE", strconv.Quote(failure),
	).Replace(notesSource))
}

// files returns the paths of all the plugin's folder holds.
func (p notesPlugin) files() []string {
	var names []string
	_ = filepath.WalkDir(p.folder, func(name string, _ os.DirEntry, _ error) error {
		names = append(names, name)
		return nil
	})
	return names
}
