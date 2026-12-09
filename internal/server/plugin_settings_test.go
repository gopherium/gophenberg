// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/pluginsettings/pluginsettingstest"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/server"
)

// notesSettingsPath is the address of the settings of the plugin notes.
const notesSettingsPath = "/api/plugin-admin/notes/settings"

// startRejection is why the settings of notes are rejected at start while its per_page variable holds banana.
const startRejection = `GOPHENBERG_PLUGIN_NOTES__PER_PAGE: must be a whole number, got "banana"`

// valuesByPlugin holds saved values by plugin id and then by setting key.
type valuesByPlugin = map[string]map[string]string

// bound returns a pointer to the manifest bound n.
func bound(n float64) *float64 {
	return &n
}

// notesSettings returns the settings the plugin notes declares, one of each of the seven types.
func notesSettings() []wire.Setting {
	return []wire.Setting{
		{
			Key: "title", Type: settings.TypeText, Default: "Notes",
			Label: "Notes title", Help: "The title the notes page shows",
		},
		{Key: "per_page", Type: settings.TypeCount, Default: "10", Min: bound(1), Max: bound(50)},
		{Key: "open", Type: settings.TypeFlag, Default: "false"},
		{Key: "keep_for", Type: settings.TypeDuration, Default: "720h"},
		{Key: "order", Type: settings.TypeChoice, Default: "newest", Options: []string{"newest", "oldest"}},
		{Key: "tags", Type: settings.TypeLines, Default: "news"},
		{Key: "api_key", Type: settings.TypeSecret},
	}
}

// notesSet returns the settings of the one compiled plugin notes, its variables read from env.
func notesSet(env map[string]string) *pluginsettings.Set {
	settingsByPlugin := map[string][]wire.Setting{"notes": notesSettings()}
	return pluginsettings.New(settingsByPlugin, func(name string) string { return env[name] }, nil)
}

// pluginListWith returns the plugin list the records give when they hold record for the compiled plugin notes.
func pluginListWith(record pluginkit.PluginRecord) heldPlugins {
	manifests := []wire.Manifest{{ID: "notes", Name: "Notes"}}
	return heldPlugins{plugins: pluginkit.Installed(manifests, map[string]pluginkit.PluginRecord{"notes": record})}
}

// activeNotesList returns the plugin list the records give when they hold notes as active.
func activeNotesList() heldPlugins {
	return pluginListWith(pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginActive})
}

// storeWithNotes returns a plugin settings store in memory holding the record of notes and no saved value.
func storeWithNotes(t *testing.T) *pluginsettingstest.MemoryStore {
	t.Helper()
	store := pluginsettingstest.NewMemoryStore()
	if err := store.AddRecord(t.Context(), "notes"); err != nil {
		t.Fatalf("AddRecord() = %v, want the record of notes added", err)
	}
	return store
}

// serverAndCookie returns a server over cfg and the cookie of an account holding accountRole.
func serverAndCookie(t *testing.T, cfg server.Config, accountRole string) (http.Handler, *http.Cookie) {
	t.Helper()
	users := newFakeUserStore()
	addWithRole(t, users, "holder@example.com", "Maria Perez", accountRole)
	cfg.Users = users
	handler := server.NewServer(cfg)
	recorder := doLogin(t, handler, `{"email":"holder@example.com","password":"correct horse battery"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login as %s status = %d, want %d", accountRole, recorder.Code, http.StatusOK)
	}
	return handler, sessionCookie(t, recorder)
}

// settingsSite is a server answering the settings of notes to an administrator, the set it reads and its store.
type settingsSite struct {
	handler http.Handler
	cookie  *http.Cookie
	set     *pluginsettings.Set
	store   *pluginsettingstest.MemoryStore
}

// newSettingsSite returns a site over records answering the settings of notes, its variables read from env.
func newSettingsSite(t *testing.T, records server.InstalledPlugins, env map[string]string) settingsSite {
	t.Helper()
	set, store := notesSet(env), storeWithNotes(t)
	cfg := server.Config{InstalledPlugins: records, PluginSettings: set, PluginSettingsStore: store}
	handler, cookie := serverAndCookie(t, cfg, role.Admin)
	return settingsSite{handler: handler, cookie: cookie, set: set, store: store}
}

// saveAndLoad saves values for notes in the store and loads them into the set, as a start reads them.
func (s settingsSite) saveAndLoad(t *testing.T, values map[string]string) {
	t.Helper()
	err := s.store.Change(t.Context(), "notes", func(map[string]string) (map[string]string, error) {
		return values, nil
	})
	if err == nil {
		err = s.set.Load(t.Context(), s.store)
	}
	if err != nil {
		t.Fatalf("saving and loading %v = %v, want the values saved and loaded", values, err)
	}
}

// storeContents returns every value the store of the site holds.
func (s settingsSite) storeContents(t *testing.T) valuesByPlugin {
	t.Helper()
	contents, err := s.store.Saved(t.Context())
	if err != nil {
		t.Fatalf("Saved() = %v, want every saved value", err)
	}
	return contents
}

// notesReadings returns each value the plugin notes reads, in the order it declares them.
func notesReadings(set *pluginsettings.Set) []string {
	notes := set.For("notes")
	return []string{
		notes.Text("title"), strconv.Itoa(notes.Count("per_page")), strconv.FormatBool(notes.Flag("open")),
		notes.Duration("keep_for").String(), notes.Text("order"), fmt.Sprint(notes.Lines("tags")),
		notes.Secret("api_key"),
	}
}

// pluginState is the state a plugin settings answer carries.
type pluginState struct {
	Plugin       string `json:"plugin"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	PausedStep   string `json:"paused_step"`
	PausedReason string `json:"paused_reason"`
}

// stateOf returns the state a plugin settings answer carries.
func stateOf(t *testing.T, recorder *httptest.ResponseRecorder) pluginState {
	t.Helper()
	var state pluginState
	if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
		t.Fatalf("reading the state of %q: %v", recorder.Body.String(), err)
	}
	return state
}

// rejectionAnswer is the status, the code and the meta a rejected request answers.
type rejectionAnswer struct {
	status int
	code   string
	meta   map[string]any
}

// rejectionOf returns the status, the code and the meta recorder holds.
func rejectionOf(t *testing.T, recorder *httptest.ResponseRecorder) rejectionAnswer {
	t.Helper()
	body := refusalOf(t, recorder)
	return rejectionAnswer{status: recorder.Code, code: body.Code, meta: body.Meta}
}

// settingLinesOf returns each setting a plugin settings answer carries as its key, its value and its source.
func settingLinesOf(t *testing.T, recorder *httptest.ResponseRecorder) []string {
	t.Helper()
	var answer struct {
		Settings []settings.FormField `json:"settings"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatalf("reading the settings of %q: %v", recorder.Body.String(), err)
	}
	settingLines := make([]string, 0, len(answer.Settings))
	for _, field := range answer.Settings {
		value := "unshown"
		if field.Value != nil {
			value = strconv.Quote(*field.Value)
		}
		settingLines = append(settingLines, field.Key+"="+value+" from "+field.Source)
	}
	return settingLines
}

// failingSettingsStore is a plugin settings store whose every read and change fails with err.
type failingSettingsStore struct {
	err error
}

// Saved answers the store's failure.
func (f failingSettingsStore) Saved(context.Context) (map[string]map[string]string, error) {
	return nil, f.err
}

// Change hands change an empty map, then answers the store's failure and saves nothing, as a failed commit does.
func (f failingSettingsStore) Change(
	_ context.Context, _ string, change func(map[string]string) (map[string]string, error),
) error {
	_, _ = change(map[string]string{})
	return f.err
}

func TestThePluginSettingsAnswerEachFieldUnderTheNamesTheAdminReads(t *testing.T) {
	t.Parallel()

	site := newSettingsSite(t, activeNotesList(), map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "25"})
	site.saveAndLoad(t, map[string]string{"title": "Field Notes"})

	recorder := ask(site.handler, site.cookie, call{http.MethodGet, notesSettingsPath, ""})

	want := map[string]any{
		"plugin": "notes", "name": "Notes", "status": "active", "paused_step": "", "paused_reason": "",
		"settings": []any{
			map[string]any{
				"key": "title", "type": "text", "label": "Notes title", "help": "The title the notes page shows",
				"default": "Notes", "value": "Field Notes", "source": "saved", "locked": false,
				"env": "GOPHENBERG_PLUGIN_NOTES__TITLE",
			},
			map[string]any{
				"key": "per_page", "type": "count", "min": float64(1), "max": float64(50), "default": "10",
				"value": "25", "source": "environment", "locked": true, "env": "GOPHENBERG_PLUGIN_NOTES__PER_PAGE",
			},
			map[string]any{
				"key": "open", "type": "flag", "default": "false", "value": "false", "source": "default",
				"locked": false, "env": "GOPHENBERG_PLUGIN_NOTES__OPEN",
			},
			map[string]any{
				"key": "keep_for", "type": "duration", "default": "720h", "value": "720h", "source": "default",
				"locked": false, "env": "GOPHENBERG_PLUGIN_NOTES__KEEP_FOR",
			},
			map[string]any{
				"key": "order", "type": "choice", "options": []any{"newest", "oldest"}, "default": "newest",
				"value": "newest", "source": "default", "locked": false, "env": "GOPHENBERG_PLUGIN_NOTES__ORDER",
			},
			map[string]any{
				"key": "tags", "type": "lines", "default": "news", "value": "news", "source": "default",
				"locked": false, "env": "GOPHENBERG_PLUGIN_NOTES__TAGS",
			},
			map[string]any{
				"key": "api_key", "type": "secret", "set": false, "source": "default", "locked": false,
				"env": "GOPHENBERG_PLUGIN_NOTES__API_KEY",
			},
		},
	}
	if got := answeredFields(t, recorder); recorder.Code != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Errorf("GET %s = %d %s, want 200 and %v", notesSettingsPath, recorder.Code, recorder.Body.String(), want)
	}
}

func TestASecretTheEnvironmentSetsIsAnsweredOnlyAsSet(t *testing.T) {
	t.Parallel()

	secret := "key-for-example-184467235"
	site := newSettingsSite(t, activeNotesList(), map[string]string{"GOPHENBERG_PLUGIN_NOTES__API_KEY": secret})

	recorder := ask(site.handler, site.cookie, call{http.MethodGet, notesSettingsPath, ""})

	var answer struct {
		Settings []map[string]any `json:"settings"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatalf("reading the settings of %q: %v", recorder.Body.String(), err)
	}
	want := map[string]any{
		"key": "api_key", "type": "secret", "set": true, "source": "environment", "locked": true,
		"env": "GOPHENBERG_PLUGIN_NOTES__API_KEY",
	}
	if !slices.ContainsFunc(answer.Settings, func(got map[string]any) bool { return reflect.DeepEqual(got, want) }) {
		t.Errorf("GET %s = %d %s, want the secret answered as %v", notesSettingsPath, recorder.Code,
			recorder.Body.String(), want)
	}
	if body := recorder.Body.String(); strings.Contains(body, secret) {
		t.Errorf("GET %s = %s, want the secret's value never shown", notesSettingsPath, body)
	}
}

func TestASaveAnswersTheWholeStateAgainAndReachesThePluginAtOnce(t *testing.T) {
	t.Parallel()

	site := newSettingsSite(t, activeNotesList(), nil)
	body := `{"title": "Field Notes", "per_page": "25", "open": "true", "keep_for": "48h", "order": "oldest",
		"tags": "news, events"}`

	recorder := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, body})

	want := []string{
		`title="Field Notes" from saved`, `per_page="25" from saved`, `open="true" from saved`,
		`keep_for="48h" from saved`, `order="oldest" from saved`, `tags="news, events" from saved`,
		`api_key=unshown from default`,
	}
	if got := settingLinesOf(t, recorder); recorder.Code != http.StatusOK || !slices.Equal(got, want) {
		t.Errorf("PATCH %s = %d %s, want 200 and %q", notesSettingsPath, recorder.Code, recorder.Body.String(), want)
	}
	wantReadings := []string{"Field Notes", "25", "true", "48h0m0s", "oldest", "[news events]", ""}
	if got := notesReadings(site.set); !slices.Equal(got, wantReadings) {
		t.Errorf("notes reads %q after the save, want %q with no restart", got, wantReadings)
	}
}

func TestAnEmptyTextIsSavedAndWinsOverTheDefault(t *testing.T) {
	t.Parallel()

	site := newSettingsSite(t, activeNotesList(), nil)

	recorder := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, `{"title": ""}`})

	if got := settingLinesOf(t, recorder); !slices.Contains(got, `title="" from saved`) {
		t.Errorf("PATCH %s with an empty title = %d %s, want 200 and the empty title saved", notesSettingsPath,
			recorder.Code, recorder.Body.String())
	}
	if got := site.storeContents(t); !reflect.DeepEqual(got, valuesByPlugin{"notes": {"title": ""}}) {
		t.Errorf("the store holds %v, want the empty title of notes", got)
	}
}

func TestAPluginPausedAtAnotherStepAnswersItsStepAndReasonAndStillTakesASave(t *testing.T) {
	t.Parallel()

	records := pluginListWith(pluginkit.PluginRecord{
		ID: "notes", State: pluginkit.PluginPaused, Step: pluginkit.StepStart, LastError: "no route table",
	})
	site := newSettingsSite(t, records, nil)

	readAnswer := ask(site.handler, site.cookie, call{http.MethodGet, notesSettingsPath, ""})
	saveAnswer := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`})

	want := pluginState{
		Plugin: "notes", Name: "Notes", Status: "paused", PausedStep: "start", PausedReason: "no route table",
	}
	for method, recorder := range map[string]*httptest.ResponseRecorder{"GET": readAnswer, "PATCH": saveAnswer} {
		if got := stateOf(t, recorder); recorder.Code != http.StatusOK || got != want {
			t.Errorf("%s %s = %d %+v, want 200 and %+v", method, notesSettingsPath, recorder.Code, got, want)
		}
	}
	if got := settingLinesOf(t, saveAnswer); !slices.Contains(got, `title="Field Notes" from saved`) {
		t.Errorf("PATCH %s shows %q, want the title saved on the paused plugin", notesSettingsPath, got)
	}
}

func TestAPluginWithNoSettingsToReadOrSaveAnswersUnknownAndKeepsItsSavedValues(t *testing.T) {
	t.Parallel()

	draftsList := heldPlugins{plugins: []pluginkit.InstalledPlugin{
		{ID: "drafts", Name: "Drafts", State: pluginkit.PluginActive},
	}}
	tests := map[string]struct {
		records heldPlugins
		plugin  string
	}{
		"a plugin the records hold as inactive": {
			pluginListWith(pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginInactive}), "notes",
		},
		"a plugin the records hold as not installed": {
			pluginListWith(pluginkit.PluginRecord{ID: "notes", State: pluginkit.PluginNotInstalled}), "notes",
		},
		"a plugin the records do not list":                     {activeNotesList(), "drafts"},
		"a plugin the records list that no compiled plugin is": {draftsList, "drafts"},
	}
	titleValues := valuesByPlugin{"notes": {"title": "Field Notes"}}

	for name, test := range tests {
		path := "/api/plugin-admin/" + test.plugin + "/settings"
		for _, request := range []call{{http.MethodGet, path, ""}, {http.MethodPatch, path, `{"title": "Garden Notes"}`}} {
			t.Run(name+" "+request.method, func(t *testing.T) {
				t.Parallel()

				site := newSettingsSite(t, test.records, nil)
				site.saveAndLoad(t, titleValues["notes"])

				recorder := ask(site.handler, site.cookie, request)

				want := rejectionAnswer{http.StatusNotFound, "plugin_unknown", map[string]any{"plugin": test.plugin}}
				if got := rejectionOf(t, recorder); !reflect.DeepEqual(got, want) {
					t.Errorf("%s %s = %+v, want %+v", request.method, path, got, want)
				}
				if storeValues := site.storeContents(t); !reflect.DeepEqual(storeValues, titleValues) {
					t.Errorf("the store holds %v, want the saved title of notes kept", storeValues)
				}
			})
		}
	}
}

func TestAPluginWhoseSettingsWereRejectedAtStartAnswersWhyAndTakesNoSave(t *testing.T) {
	t.Parallel()

	records := pluginListWith(pluginkit.PluginRecord{
		ID: "notes", State: pluginkit.PluginPaused, Step: pluginkit.StepRegister, LastError: startRejection,
	})
	site := newSettingsSite(t, records, map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "banana"})

	readAnswer := ask(site.handler, site.cookie, call{http.MethodGet, notesSettingsPath, ""})
	saveAnswer := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`})

	want := map[string]any{
		"plugin": "notes", "name": "Notes", "status": "paused", "paused_step": "register",
		"paused_reason": startRejection, "settings": []any{},
	}
	if got := answeredFields(t, readAnswer); readAnswer.Code != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Errorf("GET %s = %d %s, want 200 and %v", notesSettingsPath, readAnswer.Code, readAnswer.Body.String(), want)
	}
	wantRejection := rejectionAnswer{
		http.StatusConflict, "plugin_settings_rejected", map[string]any{"plugin": "notes", "reason": startRejection},
	}
	if got := rejectionOf(t, saveAnswer); !reflect.DeepEqual(got, wantRejection) {
		t.Errorf("PATCH %s = %+v, want %+v", notesSettingsPath, got, wantRejection)
	}
	if storeValues := site.storeContents(t); len(storeValues) != 0 {
		t.Errorf("the store holds %v, want nothing saved", storeValues)
	}
}

func TestTheConflictNamesTheRejectionOfTheSettingsNotTheReasonTheRecordsHold(t *testing.T) {
	t.Parallel()

	records := pluginListWith(pluginkit.PluginRecord{
		ID: "notes", State: pluginkit.PluginPaused, Step: pluginkit.StepRegister, LastError: "the title is too long",
	})
	site := newSettingsSite(t, records, map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "banana"})

	recorder := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`})

	if reason, _ := rejectionOf(t, recorder).meta["reason"].(string); reason != startRejection {
		t.Errorf("PATCH %s names the reason %q, want the settings' own rejection %q", notesSettingsPath, reason,
			startRejection)
	}
}

func TestAChangeTheSettingsRejectAnswersItsFirstProblemAndSavesNothing(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		env  map[string]string
		body string
		code string
		meta map[string]any
	}{
		"a key the plugin does not declare beside one it does": {
			body: `{"title": "Field Notes", "colour": "green"}`, code: "plugin_setting_unknown",
			meta: map[string]any{"plugin": "notes", "key": "colour"},
		},
		"two undeclared keys name the first by key": {
			body: `{"zone": "north", "colour": "green"}`, code: "plugin_setting_unknown",
			meta: map[string]any{"plugin": "notes", "key": "colour"},
		},
		"an undeclared key before a value its field rejects": {
			body: `{"per_page": "0", "zone": "north"}`, code: "plugin_setting_unknown",
			meta: map[string]any{"plugin": "notes", "key": "zone"},
		},
		"a field the environment sets beside one it does not": {
			env:  map[string]string{"GOPHENBERG_PLUGIN_NOTES__TITLE": "Garden Notes"},
			body: `{"title": "Field Notes", "per_page": "25"}`, code: "setting_locked",
			meta: map[string]any{"key": "title", "env": "GOPHENBERG_PLUGIN_NOTES__TITLE"},
		},
		"the first rejected field in the order the plugin declares them": {
			body: `{"order": "random", "per_page": "banana"}`, code: "setting_invalid",
			meta: map[string]any{"key": "per_page", "reason": "not_whole"},
		},
		"a count below its floor": {
			body: `{"per_page": "0"}`, code: "setting_invalid",
			meta: map[string]any{"key": "per_page", "reason": "below_min", "min": float64(1)},
		},
		"a count above its ceiling": {
			body: `{"per_page": "60"}`, code: "setting_invalid",
			meta: map[string]any{"key": "per_page", "reason": "above_max", "max": float64(50)},
		},
		"an empty flag": {
			body: `{"open": ""}`, code: "setting_invalid", meta: map[string]any{"key": "open", "reason": "not_flag"},
		},
		"a duration that does not stand above zero": {
			body: `{"keep_for": "-1h"}`, code: "setting_invalid",
			meta: map[string]any{"key": "keep_for", "reason": "not_positive"},
		},
		"a choice outside its options": {
			body: `{"order": "random"}`, code: "setting_invalid",
			meta: map[string]any{"key": "order", "reason": "not_option", "options": []any{"newest", "oldest"}},
		},
		"a secret": {
			body: `{"api_key": "key-for-example"}`, code: "setting_invalid",
			meta: map[string]any{"key": "api_key", "reason": "environment_only"},
		},
		"a secret the environment sets": {
			env:  map[string]string{"GOPHENBERG_PLUGIN_NOTES__API_KEY": "key-for-example-184467235"},
			body: `{"api_key": "another-key-for-example"}`, code: "setting_locked",
			meta: map[string]any{"key": "api_key", "env": "GOPHENBERG_PLUGIN_NOTES__API_KEY"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			site := newSettingsSite(t, activeNotesList(), test.env)
			readingsBefore := notesReadings(site.set)

			recorder := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, test.body})

			want := rejectionAnswer{http.StatusUnprocessableEntity, test.code, test.meta}
			if got := rejectionOf(t, recorder); !reflect.DeepEqual(got, want) {
				t.Errorf("PATCH %s %s = %+v, want %+v", notesSettingsPath, test.body, got, want)
			}
			if storeValues := site.storeContents(t); len(storeValues) != 0 {
				t.Errorf("the store holds %v, want nothing saved", storeValues)
			}
			if readingsAfter := notesReadings(site.set); !slices.Equal(readingsAfter, readingsBefore) {
				t.Errorf("notes reads %q after the rejected save, want %q as before", readingsAfter, readingsBefore)
			}
		})
	}
}

func TestABodyThatIsNotAnObjectOfTextValuesAnswersMalformedAndSavesNothing(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		`null`,
		`{"title": "Field Notes", "per_page": null}`,
		`{"title": "Field Notes", "per_page": 25}`,
		`["title"]`,
		`{"title": "Field Notes"} {"per_page": "25"}`,
	} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()

			site := newSettingsSite(t, activeNotesList(), nil)

			recorder := ask(site.handler, site.cookie, call{http.MethodPatch, notesSettingsPath, body})

			if got := rejectionOf(t, recorder); got.status != http.StatusBadRequest || got.code != "body_malformed" {
				t.Errorf("PATCH %s %s = %+v, want 400 body_malformed", notesSettingsPath, body, got)
			}
			if storeValues := site.storeContents(t); len(storeValues) != 0 {
				t.Errorf("the store holds %v, want nothing saved", storeValues)
			}
		})
	}
}

func TestAFailedReadOfThePluginRecordsAnswersTheCodeOfItsCause(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err    error
		status int
		code   string
	}{
		"a busy database answers busy": {
			fmt.Errorf("postgres: reading the plugin records: %w", dbkit.ErrBusy), http.StatusServiceUnavailable,
			"database_busy",
		},
		"any other failure answers the internal error": {
			errors.New("connection dropped"), http.StatusInternalServerError, "internal",
		},
	}

	for name, test := range tests {
		for _, request := range []call{
			{http.MethodGet, notesSettingsPath, ""}, {http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`},
		} {
			t.Run(name+" "+request.method, func(t *testing.T) {
				t.Parallel()

				site := newSettingsSite(t, heldPlugins{err: test.err}, nil)

				recorder := ask(site.handler, site.cookie, request)

				if got := rejectionOf(t, recorder); got.status != test.status || got.code != test.code {
					t.Errorf("%s %s = %+v, want %d %s", request.method, notesSettingsPath, got, test.status, test.code)
				}
			})
		}
	}
}

func TestAFailedSaveAnswersTheCodeOfItsCauseAndSwapsNothingIn(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err    error
		status int
		code   string
	}{
		"a busy database answers busy": {
			fmt.Errorf("postgres: saving the plugin settings: %w", dbkit.ErrBusy), http.StatusServiceUnavailable,
			"database_busy",
		},
		"any other failure answers the internal error": {
			errors.New("connection dropped"), http.StatusInternalServerError, "internal",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			set := notesSet(nil)
			cfg := server.Config{
				InstalledPlugins: activeNotesList(), PluginSettings: set, PluginSettingsStore: failingSettingsStore{test.err},
			}
			handler, cookie := serverAndCookie(t, cfg, role.Admin)

			recorder := ask(handler, cookie, call{http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`})

			if got := rejectionOf(t, recorder); got.status != test.status || got.code != test.code {
				t.Errorf("PATCH %s = %+v, want %d %s", notesSettingsPath, got, test.status, test.code)
			}
			if title := set.For("notes").Text("title"); title != "Notes" {
				t.Errorf("notes reads %q for title after a failed save, want the default Notes", title)
			}
		})
	}
}

func TestThePluginSettingsRoutesAreUnhandledWithoutWhatTheyRead(t *testing.T) {
	t.Parallel()

	tests := map[string]func(t *testing.T) server.Config{
		"without the plugin records": func(t *testing.T) server.Config {
			return server.Config{PluginSettings: notesSet(nil), PluginSettingsStore: storeWithNotes(t)}
		},
		"without the plugin settings": func(t *testing.T) server.Config {
			return server.Config{InstalledPlugins: activeNotesList(), PluginSettingsStore: storeWithNotes(t)}
		},
		"without the store of saved values": func(*testing.T) server.Config {
			return server.Config{InstalledPlugins: activeNotesList(), PluginSettings: notesSet(nil)}
		},
	}

	for name, configOf := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler, cookie := serverAndCookie(t, configOf(t), role.Admin)

			for _, request := range []call{
				{http.MethodGet, notesSettingsPath, ""}, {http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`},
			} {
				if recorder := ask(handler, cookie, request); recorder.Code != http.StatusNotFound {
					t.Errorf("%s %s = %d, want %d", request.method, notesSettingsPath, recorder.Code, http.StatusNotFound)
				}
			}
		})
	}
}

func TestThePluginSettingsAnswerARoleCarryingTheSettingsCapabilityAlone(t *testing.T) {
	t.Parallel()

	tests := map[role.Capability]int{
		role.ManageSettings:  http.StatusOK,
		role.ActivatePlugins: http.StatusForbidden,
	}

	for capability, status := range tests {
		t.Run(string(capability), func(t *testing.T) {
			t.Parallel()

			roles := role.Registry()
			if err := roles.Grant("operations", "operator", string(capability)); err != nil {
				t.Fatalf("Grant() = %v, want the plugin role granted", err)
			}
			cfg := server.Config{
				Roles: roles, InstalledPlugins: activeNotesList(), PluginSettings: notesSet(nil),
				PluginSettingsStore: storeWithNotes(t),
			}
			handler, cookie := serverAndCookie(t, cfg, "operator")

			for _, request := range []call{
				{http.MethodGet, notesSettingsPath, ""}, {http.MethodPatch, notesSettingsPath, `{"title": "Field Notes"}`},
			} {
				if recorder := ask(handler, cookie, request); recorder.Code != status {
					t.Errorf("%s %s = %d for a role carrying %s, want %d", request.method, notesSettingsPath, recorder.Code,
						capability, status)
				}
			}
		})
	}
}
