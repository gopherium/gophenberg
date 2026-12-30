// SPDX-License-Identifier: Apache-2.0

// Package counter counts visits in a table of its own, as the plugin the server install test takes from a repository.
package counter

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// pluginID names the plugin in the manifest and the host.
const pluginID = "counter"

// visitsPath is the namespace relative address that counts a visit.
const visitsPath = "/visits"

// brokenVersion is the version of the plugin that ends the whole program as it starts.
const brokenVersion = "0.3.0"

// insertVisitStatement stores one visit with its time in Unix seconds.
const insertVisitStatement = "INSERT INTO plugin_counter__visits (visited_at) VALUES ($1)"

// visitCountQuery returns the number of visits.
const visitCountQuery = "SELECT COUNT(*) FROM plugin_counter__visits"

// manifestFile is the plugin.json of the version compiled.
//
//go:embed plugin.json
var manifestFile []byte

// migrationFiles holds the plugin's migrations folder, which the site runs.
//
//go:embed migrations
var migrationFiles embed.FS

// plugin counts visits in its own table.
type plugin struct {
	db      sdk.DB
	version string
}

// Register returns the counter plugin with the version its manifest names, and opens nothing.
func Register(deps sdk.Deps) (sdk.Plugin, error) {
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(manifestFile, &manifest); err != nil {
		return nil, fmt.Errorf("counter: read plugin.json: %w", err)
	}
	return &plugin{db: deps.DB, version: manifest.Version}, nil
}

// ID returns the plugin's identifier.
func (p *plugin) ID() string {
	return pluginID
}

// Start ends the whole program in the broken version and readies nothing in every other one.
func (p *plugin) Start(context.Context) error {
	if p.version == brokenVersion {
		os.Exit(1)
	}
	return nil
}

// Stop releases nothing.
func (p *plugin) Stop(context.Context) error {
	return nil
}

// Migrations returns the plugin's migration files, its migrations folder at their root.
func (p *plugin) Migrations() fs.FS {
	return migrationFiles
}

// PublicPaths returns the addresses served without a session.
func (p *plugin) PublicPaths() []string {
	return []string{visitsPath}
}

// Routes returns the handler that counts visits.
func (p *plugin) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+visitsPath, p.countVisit)
	return mux
}

// countVisit stores a visit and answers the plugin's version and the number of visits, 500 when not counted.
func (p *plugin) countVisit(w http.ResponseWriter, r *http.Request) {
	var visits int
	_, err := p.db.Exec(r.Context(), insertVisitStatement, time.Now().Unix())
	if err == nil {
		err = p.db.QueryRow(r.Context(), visitCountQuery).Scan(&visits)
	}
	if err != nil {
		http.Error(w, "the visit was not counted", http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprintf(w, "%s %d", p.version, visits)
}
