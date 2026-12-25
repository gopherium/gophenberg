// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/examples/events"
)

// eventsExampleFeature is the feature a site answers to while it carries the events example plugin.
const eventsExampleFeature = "../../test/features/features/events-example.feature"

// eventsManifestPath is the path of the manifest the events example plugin ships with.
const eventsManifestPath = "../../examples/events/plugin.json"

// eventsReservationsRoute is the address the events example plugin takes reservations and answers seat totals at.
const eventsReservationsRoute = "/api/plugins/events/reservations"

// eventsScenario is one events example scenario: the pausing scenario and its last reservation's answer.
type eventsScenario struct {
	*pausingScenario
	reservationResponse siteResponse
}

// seatTotalBody is the seat total of one event as the events example plugin answers it.
type seatTotalBody struct {
	Event string `json:"event"`
	Seats int    `json:"seats"`
}

// bindEventsExample binds the steps of the scenarios where the site carries the events example plugin.
func (p *pausingScenario) bindEventsExample(scenarioContext *godog.ScenarioContext) {
	scenario := &eventsScenario{pausingScenario: p}
	scenarioContext.Given(`^the events example plugin is compiled into the site$`, scenario.compileEvents)
	scenarioContext.When(`^a visitor reserves (\d+) seats for the event "([^"]*)"$`, scenario.reserve)
	scenarioContext.Then(`^the site accepts the reservation$`, scenario.acceptsReservation)
	scenarioContext.Then(`^the site rejects the reservation, saying "([^"]*)"$`, scenario.rejectsReservation)
	scenarioContext.Then(`^the event "([^"]*)" holds (\d+) reserved seats$`, scenario.holdsReservedSeats)
}

// compileEvents compiles the events example plugin into the site under the manifest it ships with.
func (e *eventsScenario) compileEvents() error {
	manifestJSON, err := os.ReadFile(eventsManifestPath)
	if err != nil {
		return err
	}
	var manifest wire.Manifest
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		return err
	}
	e.compiled = append(e.compiled, listedAs(manifest.ID, events.Register)...)
	index, err := json.Marshal([]wire.Manifest{manifest})
	e.index = index
	return err
}

// reserve has a visitor with no session ask the site for seats at the event slug.
func (e *eventsScenario) reserve(seats int, slug string) error {
	response, err := e.backgroundSite.post(eventsReservationsRoute, fmt.Sprintf(`{"event": %q, "seats": %d}`, slug, seats))
	e.reservationResponse = response
	return err
}

// acceptsReservation fails unless the site answered the last reservation 201.
func (e *eventsScenario) acceptsReservation() error {
	if response := e.reservationResponse; response.status != http.StatusCreated {
		return fmt.Errorf("the reservation answered %d %q, want 201", response.status, response.body)
	}
	return nil
}

// rejectsReservation fails unless the site answered the last reservation 400, its body carrying text.
func (e *eventsScenario) rejectsReservation(text string) error {
	response := e.reservationResponse
	if response.status != http.StatusBadRequest || !strings.Contains(string(response.body), text) {
		return fmt.Errorf("the reservation answered %d %q, want 400 saying %q", response.status, response.body, text)
	}
	return nil
}

// holdsReservedSeats fails unless the site answers seats as the seat total of the event slug.
func (e *eventsScenario) holdsReservedSeats(slug string, seats int) error {
	response, err := e.backgroundSite.get(eventsReservationsRoute + "?event=" + slug)
	if err != nil || response.status != http.StatusOK {
		return fmt.Errorf("the seat total of %s answered %d %q (%v), want 200", slug, response.status, response.body, err)
	}
	var total seatTotalBody
	if err := json.Unmarshal(response.body, &total); err != nil {
		return fmt.Errorf("reading the seat total %q: %w", response.body, err)
	}
	if want := (seatTotalBody{Event: slug, Seats: seats}); total != want {
		return fmt.Errorf("the seat total of %s is %+v, want %+v", slug, total, want)
	}
	return nil
}

func TestEventsExample(t *testing.T) {
	t.Parallel()

	runOperatorFeature(t, eventsExampleFeature, postgresOperators())
}

func TestMigrateRunsTheFileOfTheEventsExampleOnSQLite(t *testing.T) {
	t.Parallel()

	manifestJSON, err := os.ReadFile(eventsManifestPath)
	if err != nil {
		t.Fatalf("reading the manifest of the events example: %v", err)
	}
	path := emptySQLiteFile(t)
	index := []byte("[" + string(manifestJSON) + "]")
	program := ProgramWithIndex(migratingSQLite(path), listedAs("events", events.Register), index)

	got := testkit.Run(t, program, "", "migrate")

	if got.Code != gonsole.ExitDone {
		t.Fatalf("migrate = %d with stderr %q, want 0", got.Code, got.Stderr)
	}
	if !hasTable(t, openSQLiteFile(t, path), "plugin_events__reservations") {
		t.Error("the file holds no plugin_events__reservations, want the table the events example creates")
	}
}
