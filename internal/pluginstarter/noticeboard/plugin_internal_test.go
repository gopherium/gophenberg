// SPDX-License-Identifier: Apache-2.0

package noticeboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

// errDatabase is the error a test has the database answer.
var errDatabase = errors.New("the database is down")

// storedNotice is one row of the table of notices.
type storedNotice struct {
	id, message string
	createdAt   int64
}

// fakeDB is the kit's share with rows of its own, which keeps the arguments of the last statement.
type fakeDB struct {
	*sdktest.DB
	rows     fakeRows
	queryErr error
	args     []any
}

// Query keeps args and answers the rows of the share, or its error.
func (d *fakeDB) Query(_ context.Context, _ string, args ...any) (sdk.Rows, error) {
	d.args = args
	return &d.rows, d.queryErr
}

// Exec keeps args and answers the error of the share.
func (d *fakeDB) Exec(_ context.Context, _ string, args ...any) (sql.Result, error) {
	d.args = args
	return nil, d.queryErr
}

// fakeRows is the answer of a query: its rows, then the error that ended them.
type fakeRows struct {
	sdk.Rows
	notices  []storedNotice
	scanErr  error
	endErr   error
	row      storedNotice
	isClosed bool
}

// Next moves to the next row and reports whether there is one.
func (r *fakeRows) Next() bool {
	if len(r.notices) == 0 {
		return false
	}
	r.row, r.notices = r.notices[0], r.notices[1:]
	return true
}

// Scan writes the row into dest, or answers the error of the rows.
func (r *fakeRows) Scan(dest ...any) error {
	*dest[0].(*string), *dest[1].(*string), *dest[2].(*int64) = r.row.id, r.row.message, r.row.createdAt
	return r.scanErr
}

// Err returns the error that ended the rows.
func (r *fakeRows) Err() error {
	return r.endErr
}

// Close marks the rows as closed.
func (r *fakeRows) Close() error {
	r.isClosed = true
	return nil
}

func TestTheNoticesAnswerWithTheirTimeAndAsManyAsTheSettingSays(t *testing.T) {
	settings := sdktest.NewSettings(t, ".")
	settings.Set("shown_notices", "2")
	db := &fakeDB{rows: fakeRows{notices: []storedNotice{
		{id: "B", message: "The shop is closed on Monday", createdAt: 1798709400250000},
		{id: "A", message: "The shop opens at nine", createdAt: 1798704000000000},
	}}}
	p := &plugin{db: db, settings: settings}

	answer := answerTo(p, http.MethodGet, "/notices", "")

	want := `[{"id":"B","message":"The shop is closed on Monday","created_at":"2026-12-31T09:30:00.25Z"},` +
		`{"id":"A","message":"The shop opens at nine","created_at":"2026-12-31T08:00:00Z"}]` + "\n"
	if got := answer.Body.String(); answer.Code != http.StatusOK || got != want {
		t.Errorf("GET /notices = %d and %s, want 200 and %s", answer.Code, got, want)
	}
	if got := answer.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("the notices have the content type %q, want application/json", got)
	}
	if !slices.Equal(db.args, []any{2}) || !db.rows.isClosed {
		t.Errorf("the query took %v and closed its rows: %v, want the count 2 and true", db.args, db.rows.isClosed)
	}
}

func TestADatabaseThatFailsAnswersTheInternalError(t *testing.T) {
	oneNotice := []storedNotice{{id: "A", message: "The shop opens at nine"}}
	tests := map[string]struct {
		db           fakeDB
		method, path string
	}{
		"the query":     {fakeDB{queryErr: errDatabase}, http.MethodGet, "/notices"},
		"a row":         {fakeDB{rows: fakeRows{notices: oneNotice, scanErr: errDatabase}}, http.MethodGet, "/notices"},
		"after the row": {fakeDB{rows: fakeRows{notices: oneNotice, endErr: errDatabase}}, http.MethodGet, "/notices"},
		"the write":     {fakeDB{queryErr: errDatabase}, http.MethodPost, "/notices/new"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p, _ := newPlugin(t)
			p.db = &tc.db

			answer := answerTo(p, tc.method, tc.path, `{"message": "The shop opens at nine"}`, writeCapability)

			if answer.Code != http.StatusInternalServerError || strings.Contains(answer.Body.String(), errDatabase.Error()) {
				t.Errorf("%s %s = %d and %q, want 500 without the reason", tc.method, tc.path, answer.Code, answer.Body)
			}
		})
	}
}

func TestAFailedRequestIsLoggedUnlessTheVisitorHasLeft(t *testing.T) {
	defaultLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(defaultLogger) })
	for name, tc := range map[string]struct{ hasLeft bool }{
		"a visitor who waits":    {hasLeft: false},
		"a visitor who has left": {hasLeft: true},
	} {
		t.Run(name, func(t *testing.T) {
			var logText strings.Builder
			slog.SetDefault(slog.New(slog.NewTextHandler(&logText, nil)))
			p, _ := newPlugin(t)
			p.db = &fakeDB{queryErr: errDatabase}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.hasLeft {
				cancel()
			}

			request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/notices", nil)
			p.Routes().ServeHTTP(httptest.NewRecorder(), request)

			if isLogged := strings.Contains(logText.String(), errDatabase.Error()); isLogged == tc.hasLeft {
				t.Errorf("the log of the failed request is %q, want the reason: %v", logText.String(), !tc.hasLeft)
			}
		})
	}
}

func TestANoticeIsStoredTrimmedWithAnIDAndItsTime(t *testing.T) {
	p, _ := newPlugin(t)
	db := &fakeDB{}
	p.db = db
	startTime := time.Now().UnixMicro()

	for range 2 {
		firstArgs := db.args
		body := `{"message": "  The café is open 👍  "}`
		answer := answerTo(p, http.MethodPost, "/notices/new", body, writeCapability)

		if answer.Code != http.StatusCreated || len(db.args) != 3 {
			t.Fatalf("POST /notices/new = %d with the arguments %v, want 201 with three", answer.Code, db.args)
		}
		if got := db.args[1]; got != "The café is open 👍" {
			t.Errorf("the message is stored as %q, want it without the spaces around it", got)
		}
		if createdAt := db.args[2].(int64); createdAt < startTime || createdAt > time.Now().UnixMicro() {
			t.Errorf("the notice is stored with the time %d, want the time of now in microseconds", createdAt)
		}
		if firstArgs != nil && firstArgs[0] == db.args[0] {
			t.Errorf("two notices have the id %v, want one each", db.args[0])
		}
	}
}

func TestANoticeOf280CharactersOfAnyAlphabetFits(t *testing.T) {
	p, db := newPlugin(t)
	message, err := json.Marshal(map[string]string{"message": string(slices.Repeat([]rune{'😀'}, 280))})
	if err != nil {
		t.Fatal(err)
	}

	answer := answerTo(p, http.MethodPost, "/notices/new", string(message), writeCapability)

	if answer.Code != http.StatusCreated || len(db.Statements()) != 1 {
		t.Errorf("POST /notices/new = %d and %q, want 201", answer.Code, answer.Body)
	}
}
