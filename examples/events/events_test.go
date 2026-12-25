// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

// reservationTime is the time the plugin's clock stands at in these tests.
var reservationTime = time.Date(2026, time.December, 13, 9, 30, 0, 0, time.UTC)

// errShareDown is the error a test has the database share answer.
var errShareDown = errors.New("the share is down")

// createStatementPattern matches a statement that creates a table or an index, capturing its name.
var createStatementPattern = regexp.MustCompile(`CREATE (?:TABLE|INDEX) (\w+)`)

// eventNotSlugAnswer is what the routes answer for an event that is not a slug.
const eventNotSlugAnswer = "event must be 1 to 64 lowercase letters, digits or hyphens, such as gophercon"

// reservationsShare is the kit's database share answering one seat total, or the error a test set, keeping each call.
type reservationsShare struct {
	*sdktest.DB
	seatTotal int
	err       error
	calls     []shareCall
}

// shareCall is one statement the plugin handed the share and its arguments.
type shareCall struct {
	query string
	args  []any
}

// seatTotalRow is a row holding one seat total, or the error its Scan answers.
type seatTotalRow struct {
	seatTotal int
	err       error
}

// newReservationsShare returns a share on PostgreSQL answering seatTotal to each query and err to each statement.
func newReservationsShare(seatTotal int, err error) *reservationsShare {
	return &reservationsShare{DB: sdktest.NewDB(sdk.Postgres), seatTotal: seatTotal, err: err}
}

// Exec keeps the statement and its arguments, and answers the error the test set.
func (s *reservationsShare) Exec(_ context.Context, query string, args ...any) (sql.Result, error) {
	s.calls = append(s.calls, shareCall{query: query, args: args})
	return nil, s.err
}

// QueryRow keeps the query and its arguments, and answers a row holding the seat total or the error the test set.
func (s *reservationsShare) QueryRow(_ context.Context, query string, args ...any) sdk.Row {
	s.calls = append(s.calls, shareCall{query: query, args: args})
	return seatTotalRow{seatTotal: s.seatTotal, err: s.err}
}

// Scan writes the seat total into its one destination, or answers the row's error.
func (r seatTotalRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*int) = r.seatTotal
	return nil
}

// Err answers the row's error.
func (r seatTotalRow) Err() error {
	return r.err
}

// pluginOver returns the events plugin over share and settings, its clock stopped at reservationTime.
func pluginOver(t *testing.T, share sdk.DB, settings sdk.Settings) *plugin {
	t.Helper()
	deps := sdktest.Deps(t, ".")
	deps.DB, deps.Settings = share, settings
	sdkPlugin, err := Register(deps)
	if err != nil {
		t.Fatalf("Register() error = %v, want the plugin", err)
	}
	eventsPlugin, isEventsPlugin := sdkPlugin.(*plugin)
	if !isEventsPlugin {
		t.Fatalf("Register() = %T, want *plugin", sdkPlugin)
	}
	eventsPlugin.now = func() time.Time { return reservationTime }
	return eventsPlugin
}

// answerTo returns what the routes of eventsPlugin answer to a request with method, target and body.
func answerTo(eventsPlugin *plugin, method, target, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	eventsPlugin.Routes().ServeHTTP(recorder, httptest.NewRequest(method, target, strings.NewReader(body)))
	return recorder
}

// manifestEngines returns the engines plugin.json lists.
func manifestEngines(t *testing.T) []string {
	t.Helper()
	manifestJSON, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatalf("reading the manifest: %v", err)
	}
	var manifest struct {
		Engines []string `json:"engines"`
	}
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		t.Fatalf("decoding the manifest: %v", err)
	}
	return manifest.Engines
}

func TestRegisterKeepsTheClockAndRunsNoStatement(t *testing.T) {
	t.Parallel()

	share := newReservationsShare(0, nil)
	deps := sdktest.Deps(t, ".")
	deps.DB = share

	sdkPlugin, err := Register(deps)

	if err != nil {
		t.Fatalf("Register() error = %v, want the plugin", err)
	}
	if eventsPlugin, isEventsPlugin := sdkPlugin.(*plugin); !isEventsPlugin || eventsPlugin.now == nil {
		t.Errorf("Register() = %#v, want the events plugin holding a clock", sdkPlugin)
	}
	if len(share.calls) != 0 {
		t.Errorf("Register() handed the share %v, want no statement", share.calls)
	}
}

func TestTheManifestListsBothEnginesAndTheFilesKeepTheRulesOnEach(t *testing.T) {
	t.Parallel()

	eventsPlugin := pluginOver(t, newReservationsShare(0, nil), sdktest.NewSettings(t, "."))
	engines := manifestEngines(t)

	if want := []string{string(sdk.Postgres), string(sdk.SQLite)}; !slices.Equal(engines, want) {
		t.Fatalf("plugin.json lists the engines %q, want %q", engines, want)
	}
	if err := rules.CheckMigrations(eventsPlugin, engines); err != nil {
		t.Errorf("CheckMigrations() = %v, want the migration files accepted", err)
	}
	for _, engine := range engines {
		files, err := rules.EngineMigrations(eventsPlugin.Migrations(), sdk.Engine(engine))
		if err != nil {
			t.Fatalf("EngineMigrations(%s) error = %v", engine, err)
		}
		entries, err := fs.ReadDir(files, ".")
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		if want := []string{"00001_create_reservations.sql"}; err != nil || !slices.Equal(names, want) {
			t.Errorf("%s runs %q (%v), want %q", engine, names, err, want)
		}
	}
}

func TestTheMigrationNamesEachTableAndIndexUnderThePluginsPrefix(t *testing.T) {
	t.Parallel()

	eventsPlugin := pluginOver(t, newReservationsShare(0, nil), sdktest.NewSettings(t, "."))
	statements, err := fs.ReadFile(eventsPlugin.Migrations(), "migrations/shared/00001_create_reservations.sql")
	if err != nil {
		t.Fatalf("reading the migration file: %v", err)
	}

	createStatements := createStatementPattern.FindAllStringSubmatch(string(statements), -1)

	prefix := rules.TablePrefix(eventsPlugin.ID())
	names := make([]string, 0, len(createStatements))
	for _, createStatement := range createStatements {
		names = append(names, createStatement[1])
		if !strings.HasPrefix(createStatement[1], prefix) {
			t.Errorf("the migration creates %s, want every name under %s", createStatement[1], prefix)
		}
	}
	want := []string{"plugin_events__reservations", "plugin_events__reservations_event_slug"}
	if !slices.Equal(names, want) {
		t.Errorf("the migration creates %q, want %q", names, want)
	}
}

func TestPublicPathsOpenTheReservationsRouteToVisitors(t *testing.T) {
	t.Parallel()

	eventsPlugin := pluginOver(t, newReservationsShare(0, nil), sdktest.NewSettings(t, "."))

	if got, want := eventsPlugin.PublicPaths(), []string{"/reservations"}; !slices.Equal(got, want) {
		t.Errorf("PublicPaths() = %q, want %q", got, want)
	}
}

func TestAReservationStoresTheEventTheSeatsAndTheTimeAndAnswers201(t *testing.T) {
	t.Parallel()

	share := newReservationsShare(0, nil)
	eventsPlugin := pluginOver(t, share, sdktest.NewSettings(t, "."))

	answer := answerTo(eventsPlugin, http.MethodPost, "/reservations", `{"event": "gophercon", "seats": 3}`)

	if answer.Code != http.StatusCreated {
		t.Errorf("the reservation answered %d %q, want 201", answer.Code, answer.Body)
	}
	if len(share.calls) != 1 || !strings.HasPrefix(share.calls[0].query, "INSERT INTO plugin_events__reservations ") ||
		!slices.Equal(share.calls[0].args, []any{"gophercon", 3, reservationTime.Unix()}) {
		t.Errorf("the share was handed %v, want one insert of gophercon, 3 seats and %d", share.calls,
			reservationTime.Unix())
	}
}

func TestAReservationTheCheckRejectsAnswers400AndStoresNothing(t *testing.T) {
	t.Parallel()

	sixtyFiveByteEvent := strings.Repeat("a", 65)
	for name, testCase := range map[string]struct {
		body string
		want string
	}{
		"no JSON": {
			body: `gophercon, 3`, want: `the body must be JSON such as {"event": "gophercon", "seats": 3}`,
		},
		"two reservations": {
			body: `{"event": "gophercon", "seats": 3}{"event": "gophercon", "seats": 4}`,
			want: `the body must be JSON such as {"event": "gophercon", "seats": 3}`,
		},
		"no event":               {body: `{"event": "", "seats": 3}`, want: eventNotSlugAnswer},
		"an event with NUL":      {body: `{"event": "go\u0000con", "seats": 3}`, want: eventNotSlugAnswer},
		"an event of 65 bytes":   {body: `{"event": "` + sixtyFiveByteEvent + `", "seats": 3}`, want: eventNotSlugAnswer},
		"an event with capitals": {body: `{"event": "GopherCon", "seats": 3}`, want: eventNotSlugAnswer},
		"no seats":               {body: `{"event": "gophercon", "seats": 0}`, want: "seats must be from 1 to 4"},
		"seats over 4":           {body: `{"event": "gophercon", "seats": 5}`, want: "seats must be from 1 to 4"},
		"negative seats":         {body: `{"event": "gophercon", "seats": -2}`, want: "seats must be from 1 to 4"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			share := newReservationsShare(0, nil)
			eventsPlugin := pluginOver(t, share, sdktest.NewSettings(t, "."))

			answer := answerTo(eventsPlugin, http.MethodPost, "/reservations", testCase.body)

			if answer.Code != http.StatusBadRequest || !strings.Contains(answer.Body.String(), testCase.want) {
				t.Errorf("the reservation answered %d %q, want 400 saying %q", answer.Code, answer.Body, testCase.want)
			}
			if len(share.calls) != 0 {
				t.Errorf("the share was handed %v, want no statement", share.calls)
			}
		})
	}
}

func TestAReservationBodyOverTheReadLimitAnswers413AndStoresNothing(t *testing.T) {
	t.Parallel()

	for name, oversizedBody := range map[string]string{
		"a long event":                     `{"event": "` + strings.Repeat("a", 1024) + `", "seats": 3}`,
		"a reservation with spaces behind": `{"event": "gophercon", "seats": 3}` + strings.Repeat(" ", 1024),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			share := newReservationsShare(0, nil)
			eventsPlugin := pluginOver(t, share, sdktest.NewSettings(t, "."))

			answer := answerTo(eventsPlugin, http.MethodPost, "/reservations", oversizedBody)

			want := "the body must hold at most 1024 bytes"
			if answer.Code != http.StatusRequestEntityTooLarge || !strings.Contains(answer.Body.String(), want) {
				t.Errorf("the reservation answered %d %q, want 413 saying %q", answer.Code, answer.Body, want)
			}
			if len(share.calls) != 0 {
				t.Errorf("the share was handed %v, want no statement", share.calls)
			}
		})
	}
}

func TestAReservationTakesAnEventOfLowercaseLettersDigitsAndHyphensUpTo64Bytes(t *testing.T) {
	t.Parallel()

	for _, event := range []string{"go-meetup-2027", strings.Repeat("a", 64), "7"} {
		t.Run(event, func(t *testing.T) {
			t.Parallel()

			share := newReservationsShare(0, nil)
			eventsPlugin := pluginOver(t, share, sdktest.NewSettings(t, "."))

			answer := answerTo(eventsPlugin, http.MethodPost, "/reservations", `{"event": "`+event+`", "seats": 1}`)

			if answer.Code != http.StatusCreated || len(share.calls) != 1 || share.calls[0].args[0] != event {
				t.Errorf("the reservation answered %d %q and handed the share %v, want 201 and one insert of %s",
					answer.Code, answer.Body, share.calls, event)
			}
		})
	}
}

func TestAReservationTakesAsManySeatsAsTheSettingAllows(t *testing.T) {
	t.Parallel()

	settings := sdktest.NewSettings(t, ".")
	settings.Set("max_seats", "10")
	eventsPlugin := pluginOver(t, newReservationsShare(0, nil), settings)

	tenSeatsAnswer := answerTo(eventsPlugin, http.MethodPost, "/reservations", `{"event": "gophercon", "seats": 10}`)
	elevenSeatsAnswer := answerTo(eventsPlugin, http.MethodPost, "/reservations", `{"event": "gophercon", "seats": 11}`)

	if tenSeatsAnswer.Code != http.StatusCreated {
		t.Errorf("10 seats answered %d %q, want 201", tenSeatsAnswer.Code, tenSeatsAnswer.Body)
	}
	if want := "seats must be from 1 to 10"; elevenSeatsAnswer.Code != http.StatusBadRequest ||
		!strings.Contains(elevenSeatsAnswer.Body.String(), want) {
		t.Errorf("11 seats answered %d %q, want 400 saying %q", elevenSeatsAnswer.Code, elevenSeatsAnswer.Body, want)
	}
}

func TestAReservationTheShareRejectsAnswers500(t *testing.T) {
	t.Parallel()

	eventsPlugin := pluginOver(t, newReservationsShare(0, errShareDown), sdktest.NewSettings(t, "."))

	answer := answerTo(eventsPlugin, http.MethodPost, "/reservations", `{"event": "gophercon", "seats": 3}`)

	if answer.Code != http.StatusInternalServerError || strings.Contains(answer.Body.String(), errShareDown.Error()) {
		t.Errorf("the reservation answered %d %q, want 500 without the share's error", answer.Code, answer.Body)
	}
}

func TestTheSeatTotalAnswersTheSeatsReservedForTheEvent(t *testing.T) {
	t.Parallel()

	share := newReservationsShare(7, nil)
	eventsPlugin := pluginOver(t, share, sdktest.NewSettings(t, "."))

	answer := answerTo(eventsPlugin, http.MethodGet, "/reservations?event=gophercon", "")

	if answer.Code != http.StatusOK || answer.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("the seat total answered %d as %q, want 200 as JSON", answer.Code, answer.Header().Get("Content-Type"))
	}
	if want := "{\"event\":\"gophercon\",\"seats\":7}\n"; answer.Body.String() != want {
		t.Errorf("the seat total answered %q, want %q", answer.Body, want)
	}
	if len(share.calls) != 1 || !strings.HasPrefix(share.calls[0].query, "SELECT ") ||
		!slices.Equal(share.calls[0].args, []any{"gophercon"}) {
		t.Errorf("the share was handed %v, want one query for gophercon", share.calls)
	}
}

func TestTheSeatTotalOfAnEventThatIsNotASlugAnswers400(t *testing.T) {
	t.Parallel()

	for name, target := range map[string]string{
		"no event":              "/reservations",
		"an empty event":        "/reservations?event=",
		"an event with NUL":     "/reservations?event=go%00con",
		"an event not in UTF-8": "/reservations?event=go%ffcon",
		"an event of 65 bytes":  "/reservations?event=" + strings.Repeat("a", 65),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			share := newReservationsShare(7, nil)
			eventsPlugin := pluginOver(t, share, sdktest.NewSettings(t, "."))

			answer := answerTo(eventsPlugin, http.MethodGet, target, "")

			if answer.Code != http.StatusBadRequest || !strings.Contains(answer.Body.String(), eventNotSlugAnswer) {
				t.Errorf("the seat total answered %d %q, want 400 saying %q", answer.Code, answer.Body, eventNotSlugAnswer)
			}
			if len(share.calls) != 0 {
				t.Errorf("the share was handed %v, want no query", share.calls)
			}
		})
	}
}

func TestTheSeatTotalTheShareCannotReadAnswers500(t *testing.T) {
	t.Parallel()

	eventsPlugin := pluginOver(t, newReservationsShare(0, errShareDown), sdktest.NewSettings(t, "."))

	answer := answerTo(eventsPlugin, http.MethodGet, "/reservations?event=gophercon", "")

	if answer.Code != http.StatusInternalServerError || strings.Contains(answer.Body.String(), errShareDown.Error()) {
		t.Errorf("the seat total answered %d %q, want 500 without the share's error", answer.Code, answer.Body)
	}
}
