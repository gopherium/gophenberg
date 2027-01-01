// SPDX-License-Identifier: Apache-2.0

// Package noticeboard serves short notices to every visitor and lets the accounts that enter the admin write them.
package noticeboard

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// pluginID is the id of the plugin, the same as in plugin.json.
	pluginID = "notice-board"
	// noticesPath is the address that answers the newest notices to every visitor.
	noticesPath = "/notices"
	// newNoticePath is the address that stores a notice. Only an address that is not public gets to know the account.
	newNoticePath = "/notices/new"
	// writeCapability is what an account needs to write a notice. Administrators, editors and authors have it.
	writeCapability = "access_admin"
	// shownNoticesSetting is the key of the setting that says how many notices one answer holds.
	shownNoticesSetting = "shown_notices"
	// maxBodyBytes is the most bytes the body of a new notice may hold.
	maxBodyBytes = 4096
)

const (
	// newestNoticesQuery returns the newest notices.
	newestNoticesQuery = "SELECT id, message, created_at FROM plugin_notice_board__notices " +
		"ORDER BY created_at DESC, id LIMIT $1"
	// insertNoticeStatement stores one notice: its id, its message and when it was written in Unix microseconds.
	insertNoticeStatement = "INSERT INTO plugin_notice_board__notices (id, message, created_at) VALUES ($1, $2, $3)"
)

// messagePattern matches the message of a notice, which is one line.
var messagePattern = regexp.MustCompile(`^[^\p{Cc}\p{Zl}\p{Zp}]{1,280}$`)

// migrationFiles holds the SQL files that create the table of the plugin.
//
//go:embed migrations
var migrationFiles embed.FS

// plugin is the plugin with what the site lends it.
type plugin struct {
	db       sdk.DB
	settings sdk.Settings
}

// notice is one notice as the plugin answers it.
type notice struct {
	ID        string    `json:"id"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

// Register returns the plugin over what the site lends it.
func Register(deps sdk.Deps) (sdk.Plugin, error) {
	return &plugin{db: deps.DB, settings: deps.Settings}, nil
}

// ID returns the id of the plugin.
func (p *plugin) ID() string {
	return pluginID
}

// Start starts nothing.
func (p *plugin) Start(context.Context) error {
	return nil
}

// Stop stops nothing.
func (p *plugin) Stop(context.Context) error {
	return nil
}

// Migrations returns the SQL files, which the site runs before Start.
func (p *plugin) Migrations() fs.FS {
	return migrationFiles
}

// PublicPaths returns the addresses that need no login.
func (p *plugin) PublicPaths() []string {
	return []string{noticesPath}
}

// Routes returns the handler of the addresses below /api/plugins/notice-board.
func (p *plugin) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+noticesPath, p.serveNotices)
	mux.HandleFunc("POST "+newNoticePath, p.storeNotice)
	return mux
}

// serveNotices answers the newest notices, as many as the setting says.
func (p *plugin) serveNotices(w http.ResponseWriter, r *http.Request) {
	notices, err := p.newestNotices(r.Context(), p.settings.Count(shownNoticesSetting))
	if err != nil {
		answerInternalError(w, r, "the notices were not read", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(notices)
}

// newestNotices returns at most count notices, the newest first.
func (p *plugin) newestNotices(ctx context.Context, count int) ([]notice, error) {
	rows, err := p.db.Query(ctx, newestNoticesQuery, count)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	notices := []notice{}
	for rows.Next() {
		var n notice
		var createdAt int64
		if err := rows.Scan(&n.ID, &n.Message, &createdAt); err != nil {
			return nil, err
		}
		n.CreatedAt = time.UnixMicro(createdAt).UTC()
		notices = append(notices, n)
	}
	return notices, rows.Err()
}

// storeNotice stores the notice in the body when the account may write one.
func (p *plugin) storeNotice(w http.ResponseWriter, r *http.Request) {
	session, _ := sdk.SessionFrom(r.Context())
	if !session.Can(writeCapability) {
		http.Error(w, "your account may not write notices", http.StatusForbidden)
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	text, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err == nil {
		err = json.Unmarshal(text, &body)
	}
	message := strings.TrimSpace(body.Message)
	if err != nil || !messagePattern.MatchString(message) {
		http.Error(w, `send JSON such as {"message": "The shop opens at nine"}, with one line of at most 280 characters`,
			http.StatusBadRequest)
		return
	}
	if _, err := p.db.Exec(r.Context(), insertNoticeStatement, rand.Text(), message, time.Now().UnixMicro()); err != nil {
		answerInternalError(w, r, "the notice was not stored", err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// answerInternalError answers 500 with message but without err, which it logs unless the visitor has left.
func answerInternalError(w http.ResponseWriter, r *http.Request, message string, err error) {
	if r.Context().Err() == nil {
		slog.ErrorContext(r.Context(), message, "plugin", pluginID, "error", err)
	}
	http.Error(w, message, http.StatusInternalServerError)
}
