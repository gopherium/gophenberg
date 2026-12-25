// SPDX-License-Identifier: Apache-2.0

// Package events takes reservations for events and keeps them in a table of its own.
package events

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// pluginID names the plugin in the manifest and the host.
const pluginID = "events"

// reservationsPath is the namespace relative address that takes reservations and answers seat totals.
const reservationsPath = "/reservations"

// maxSeatsSetting is the key of the setting that caps the seats one reservation takes.
const maxSeatsSetting = "max_seats"

// maxReservationBytes is the most a reservation body may hold, well above the largest valid reservation.
const maxReservationBytes = 1024

// insertReservationStatement stores one reservation: its event, its seats and when it was made in Unix seconds.
const insertReservationStatement = "INSERT INTO plugin_events__reservations (event_slug, seats, created_at) " +
	"VALUES ($1, $2, $3)"

// seatTotalQuery returns the seats reserved for one event, 0 when it holds no reservation.
const seatTotalQuery = "SELECT COALESCE(SUM(seats), 0) FROM plugin_events__reservations WHERE event_slug = $1"

// eventSlugPattern matches an event slug: 1 to 64 lowercase letters, digits or hyphens.
var eventSlugPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// errEventNotSlug rejects a reservation or a seat total whose event is not a slug.
var errEventNotSlug = errors.New("event must be 1 to 64 lowercase letters, digits or hyphens, such as gophercon")

// migrationFiles holds the plugin's migrations folder, which the site runs.
//
//go:embed migrations
var migrationFiles embed.FS

// plugin takes reservations for events and keeps them in its own table.
type plugin struct {
	db       sdk.DB
	settings sdk.Settings
	now      func() time.Time
}

// reservationRequest is the JSON a visitor sends to reserve seats for one event.
type reservationRequest struct {
	Event string `json:"event"`
	Seats int    `json:"seats"`
}

// seatTotal is one event and the seats reserved for it.
type seatTotal struct {
	Event string `json:"event"`
	Seats int    `json:"seats"`
}

// Register returns the events plugin, which keeps the database share, its settings and a clock, and opens nothing.
func Register(deps sdk.Deps) (sdk.Plugin, error) {
	return &plugin{db: deps.DB, settings: deps.Settings, now: time.Now}, nil
}

// ID returns the plugin's identifier.
func (p *plugin) ID() string {
	return pluginID
}

// Start readies nothing.
func (p *plugin) Start(context.Context) error {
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
	return []string{reservationsPath}
}

// Routes returns the handler that takes reservations and serves seat totals.
func (p *plugin) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+reservationsPath, p.storeReservation)
	mux.HandleFunc("GET "+reservationsPath, p.serveSeatTotal)
	return mux
}

// checkEventSlug rejects an event that is not 1 to 64 lowercase letters, digits or hyphens.
func checkEventSlug(event string) error {
	if !eventSlugPattern.MatchString(event) {
		return errEventNotSlug
	}
	return nil
}

// checkReservation rejects a reservation whose event is not a slug or whose seats are outside 1 to maxSeats.
func checkReservation(reservation reservationRequest, maxSeats int) error {
	if err := checkEventSlug(reservation.Event); err != nil {
		return err
	}
	if reservation.Seats < 1 || reservation.Seats > maxSeats {
		return fmt.Errorf("seats must be from 1 to %d", maxSeats)
	}
	return nil
}

// storeReservation stores a visitor's reservation and answers 201, 400 or 413 for one it rejects, 500 when not stored.
func (p *plugin) storeReservation(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReservationBytes))
	var reservation reservationRequest
	if err == nil {
		err = json.Unmarshal(body, &reservation)
	}
	if err != nil {
		answerUnreadBody(w, err)
		return
	}
	if err := checkReservation(reservation, p.settings.Count(maxSeatsSetting)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_, err = p.db.Exec(r.Context(), insertReservationStatement, reservation.Event, reservation.Seats, p.now().Unix())
	if err != nil {
		http.Error(w, "the reservation was not stored", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// answerUnreadBody answers 413 for a body over maxReservationBytes and 400 for one that is not a reservation's JSON.
func answerUnreadBody(w http.ResponseWriter, err error) {
	var tooLargeErr *http.MaxBytesError
	if errors.As(err, &tooLargeErr) {
		http.Error(w, fmt.Sprintf("the body must hold at most %d bytes", maxReservationBytes),
			http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, `the body must be JSON such as {"event": "gophercon", "seats": 3}`, http.StatusBadRequest)
}

// serveSeatTotal answers the seats reserved for the event the query names, 400 for no slug, 500 when not read.
func (p *plugin) serveSeatTotal(w http.ResponseWriter, r *http.Request) {
	total := seatTotal{Event: r.URL.Query().Get("event")}
	if err := checkEventSlug(total.Event); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := p.db.QueryRow(r.Context(), seatTotalQuery, total.Event).Scan(&total.Seats); err != nil {
		http.Error(w, "the seat total was not read", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(total)
}
