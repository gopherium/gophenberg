// SPDX-License-Identifier: Apache-2.0

package pluginsettings_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/pluginsettings/pluginsettingstest"
)

// rejectedValueLine starts the log line of a saved value its field rejects.
const rejectedValueLine = `level=WARN msg="plugin setting stored value rejected, the default applies"`

// saveTimeout is how long a load and a save of one set may take while a save of another set waits in its store.
const saveTimeout = 10 * time.Second

// errUnreachable is the failure every failing store answers.
var errUnreachable = errors.New("the database is unreachable")

// valuesByPlugin holds saved values by plugin id and then by setting key.
type valuesByPlugin = map[string]map[string]string

// failingStore is a plugin settings store whose every read fails and whose every change fails at its commit.
type failingStore struct{}

// Saved answers the store's failure.
func (failingStore) Saved(context.Context) (map[string]map[string]string, error) {
	return nil, errUnreachable
}

// Change hands change an empty map and answers the store's failure, as a commit that fails does.
func (failingStore) Change(
	_ context.Context, _ string, change func(storedValues map[string]string) (map[string]string, error),
) error {
	_, _ = change(map[string]string{})
	return errUnreachable
}

// unreadableStore is a memory store whose every read fails, so a save that read back would fail.
type unreadableStore struct {
	*pluginsettingstest.MemoryStore
}

// Saved answers the store's failure.
func (unreadableStore) Saved(context.Context) (map[string]map[string]string, error) {
	return nil, errUnreachable
}

// blockingStore is a memory store whose every change signals changeStarts and waits until release is closed.
type blockingStore struct {
	*pluginsettingstest.MemoryStore
	changeStarts chan<- struct{}
	release      <-chan struct{}
}

// Change signals changeStarts, waits until release is closed and then changes the memory store.
func (s blockingStore) Change(
	ctx context.Context, id string, change func(storedValues map[string]string) (map[string]string, error),
) error {
	s.changeStarts <- struct{}{}
	<-s.release
	return s.MemoryStore.Change(ctx, id, change)
}

// change is one save of one plugin's settings.
type change struct {
	id     string
	values map[string]string
}

// feedSettings returns the one count the plugin feed declares, per_page with the default 20 and the max 50.
func feedSettings() []wire.Setting {
	return []wire.Setting{{Key: "per_page", Type: settings.TypeCount, Default: "20", Max: bound(50)}}
}

// must stops the test when err is not nil.
func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// noSaveError reports err from a save that should have gone through, without stopping the test.
func noSaveError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("Save error = %v, want the change saved", err)
	}
}

// memoryStoreOf returns a memory store with a record for each plugin of contents and the values saved for it.
func memoryStoreOf(t *testing.T, contents valuesByPlugin) *pluginsettingstest.MemoryStore {
	t.Helper()
	store := pluginsettingstest.NewMemoryStore()
	for id, values := range contents {
		must(t, store.AddRecord(t.Context(), id))
		must(t, store.Change(t.Context(), id, func(map[string]string) (map[string]string, error) {
			return values, nil
		}))
	}
	return store
}

// storeContents returns every value store holds.
func storeContents(t *testing.T, store pluginsettings.Store) valuesByPlugin {
	t.Helper()
	contents, err := store.Saved(t.Context())
	must(t, err)
	return contents
}

// fieldLines returns each field as its key, source, lock and value, a secret's value as whether it is set.
func fieldLines(fields []settings.FormField) []string {
	lines := make([]string, 0, len(fields))
	for _, field := range fields {
		lines = append(lines, fmt.Sprintf("%s %s locked=%t %s", field.Key, field.Source, field.Locked, valueOf(field)))
	}
	return lines
}

// valueOf returns the value a field shows, or for a secret whether it is set.
func valueOf(field settings.FormField) string {
	if field.Set != nil {
		return "set=" + strconv.FormatBool(*field.Set)
	}
	return strconv.Quote(*field.Value)
}

// saveAtOnce runs every change through set and store at the same time as reads of notes, and waits for all of them.
func saveAtOnce(t *testing.T, set *pluginsettings.Set, store pluginsettings.Store, changes []change) {
	t.Helper()
	var saves sync.WaitGroup
	for _, c := range changes {
		saves.Go(func() { noSaveError(t, set.Save(t.Context(), store, c.id, c.values)) })
		saves.Go(func() { readings(set.For("notes")) })
	}
	saves.Wait()
}

// resultBeforeTimeout returns what results answers, and false when it answers nothing within saveTimeout.
func resultBeforeTimeout(results <-chan error) (error, bool) {
	select {
	case err := <-results:
		return err, true
	case <-time.After(saveTimeout):
		return nil, false
	}
}

func TestLoadSwapsTheSavedValuesInForAReaderAlreadyLent(t *testing.T) {
	t.Parallel()

	set, logs := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__OPEN": "true"})
	notes := set.For("notes")
	store := memoryStoreOf(t, valuesByPlugin{"notes": {
		"title": "Field Notes", "per_page": "25", "open": "false",
		"keep_for": "2h", "order": "oldest", "tags": "news, events",
	}})

	must(t, set.Load(t.Context(), store))

	want := []string{"Field Notes", "25", "true", "2h0m0s", "oldest", `["news" "events"]`, ""}
	if got := readings(notes); !slices.Equal(got, want) {
		t.Errorf("the reader lent before Load reads %q, want the saved values under the environment's %q", got, want)
	}
	if logs.Len() != 0 {
		t.Errorf("the log holds %q, want no line for saved values every field takes", logs)
	}
}

func TestAFailedSavedReadReturnsItsErrorAndSwapsNothing(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(nil)
	must(t, set.Load(t.Context(), memoryStoreOf(t, valuesByPlugin{"notes": {"title": "Field Notes"}})))

	err := set.Load(t.Context(), failingStore{})

	if err != errUnreachable {
		t.Errorf("Load over a failing read = %v, want %v as the store answered it", err, errUnreachable)
	}
	if got := set.For("notes").Text("title"); got != "Field Notes" {
		t.Errorf("notes reads %q for title after a failed read, want Field Notes as loaded before", got)
	}
}

func TestARejectedSavedValueFallsBackToTheDefaultAndLogsOncePerPluginAndKey(t *testing.T) {
	t.Parallel()

	set, logs := setOver(map[string][]wire.Setting{"notes": notesDeclared(), "feed": feedSettings()}, nil)
	store := memoryStoreOf(t, valuesByPlugin{"notes": {"per_page": "60", "order": "random"}, "feed": {"per_page": "60"}})

	must(t, set.Load(t.Context(), store))
	must(t, set.Save(t.Context(), store, "notes", map[string]string{"title": "Field Notes"}))
	must(t, set.Load(t.Context(), store))

	got := fmt.Sprintf("%d %s %d", set.For("notes").Count("per_page"), set.For("notes").Text("order"),
		set.For("feed").Count("per_page"))
	if got != "10 newest 20" {
		t.Errorf("the rejected saved values read %q, want the defaults 10 newest 20", got)
	}
	for _, line := range []string{
		rejectedValueLine + " plugin=notes key=per_page reason=above_max",
		rejectedValueLine + " plugin=notes key=order reason=not_option",
		rejectedValueLine + " plugin=feed key=per_page reason=above_max",
	} {
		if lines := linesHolding(logs, line); lines != 1 {
			t.Errorf("the log holds %d lines %q, want 1:\n%s", lines, line, logs)
		}
	}
	want := valuesByPlugin{
		"notes": {"per_page": "60", "order": "random", "title": "Field Notes"}, "feed": {"per_page": "60"},
	}
	if contents := storeContents(t, store); !reflect.DeepEqual(contents, want) {
		t.Errorf("the store holds %v, want the rejected values left alone %v", contents, want)
	}
}

func TestASavedSecretIsNeverTaken(t *testing.T) {
	t.Parallel()

	set, logs := notesSet(nil)

	must(t, set.Load(t.Context(), memoryStoreOf(t, valuesByPlugin{"notes": {"api_key": knownSecret}})))

	if got := set.For("notes").Secret("api_key"); got != "" {
		t.Errorf("notes reads %q for api_key, want no secret from the saved values", got)
	}
	fields, _ := set.Fields("notes")
	if lines := fieldLines(fields); !slices.Contains(lines, "api_key default locked=false set=false") {
		t.Errorf("Fields(notes) = %q, want api_key from its default and not set", lines)
	}
	line := rejectedValueLine + " plugin=notes key=api_key reason=environment_only"
	if lines := linesHolding(logs, line); lines != 1 {
		t.Errorf("the log holds %d lines %q, want 1:\n%s", lines, line, logs)
	}
	if strings.Contains(logs.String(), knownSecret) {
		t.Errorf("the log holds the secret:\n%s", logs)
	}
}

func TestAPluginRejectedAtStartKeepsNoValuesAndAnswersNoFields(t *testing.T) {
	t.Parallel()

	set, logs := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "banana"})

	must(t, set.Load(t.Context(), memoryStoreOf(t, valuesByPlugin{"notes": {"title": "Field Notes", "order": "random"}})))

	if got := set.For("notes").Text("title"); got != "" {
		t.Errorf("the rejected notes reads %q for title, want nothing", got)
	}
	if fields, isKnown := set.Fields("notes"); !isKnown || !reflect.DeepEqual(fields, []settings.FormField{}) {
		t.Errorf("Fields(notes) = %v, %t, want no fields and true for a plugin rejected at start", fields, isKnown)
	}
	if lines := linesHolding(logs, rejectedValueLine); lines != 0 {
		t.Errorf("the log holds %d stored value lines, want none for a plugin rejected at start:\n%s", lines, logs)
	}
	if set.Rejection("notes") == nil {
		t.Error("notes keeps no rejection after Load, want the rejection of its per_page kept")
	}
}

func TestFieldsDescribesEachSettingInManifestOrderWithTheValueInEffect(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "25"})
	must(t, set.Load(t.Context(), memoryStoreOf(t, valuesByPlugin{"notes": {"title": "Field Notes", "per_page": "30"}})))

	fields, isKnown := set.Fields("notes")

	want := []string{
		`title saved locked=false "Field Notes"`,
		`per_page environment locked=true "25"`,
		`open default locked=false "false"`,
		`keep_for default locked=false "720h"`,
		`order default locked=false "newest"`,
		`tags default locked=false "news"`,
		`api_key default locked=false set=false`,
	}
	if got := fieldLines(fields); !isKnown || !slices.Equal(got, want) {
		t.Errorf("Fields(notes) = %q, %t, want %q and true", got, isKnown, want)
	}
}

func TestFieldsKnowsOnlyTheCompiledPlugins(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(nil)
	cases := []struct {
		id      string
		fields  []settings.FormField
		isKnown bool
	}{
		{"gallery", []settings.FormField{}, true},
		{"unlisted", nil, false},
	}
	for _, c := range cases {
		if fields, isKnown := set.Fields(c.id); isKnown != c.isKnown || !reflect.DeepEqual(fields, c.fields) {
			t.Errorf("Fields(%q) = %#v, %t, want %#v, %t", c.id, fields, isKnown, c.fields, c.isKnown)
		}
	}
}

func TestSaveRejectsAnUnknownOrRejectedPluginBeforeItsChange(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(nil)
	setWithRejection, _ := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "banana"})

	unknownErr := set.Save(t.Context(), failingStore{}, "unlisted", map[string]string{"title": "Field Notes"})
	rejectionErr := setWithRejection.Save(t.Context(), failingStore{}, "notes", map[string]string{"title": "Field Notes"})

	if !errors.Is(unknownErr, pluginsettings.ErrPluginUnknown) {
		t.Errorf("Save(unlisted) = %v, want ErrPluginUnknown", unknownErr)
	}
	if !errors.Is(rejectionErr, pluginsettings.ErrSettingsRejected) {
		t.Errorf("Save(notes) of a plugin rejected at start = %v, want ErrSettingsRejected", rejectionErr)
	}
	if !errors.Is(rejectionErr, setWithRejection.Rejection("notes")) {
		t.Errorf("Save(notes) of a plugin rejected at start = %v, want its rejection wrapped", rejectionErr)
	}
	want := `pluginsettings: the plugin's settings were rejected at start: ` +
		`GOPHENBERG_PLUGIN_NOTES__PER_PAGE: must be a whole number, got "banana"`
	if got := errorText(rejectionErr); got != want {
		t.Errorf("Save(notes) of a plugin rejected at start says %q, want %q", got, want)
	}
}

func TestSaveAnswersTheChangeErrorOfTheFirstProblemAsItIs(t *testing.T) {
	t.Parallel()

	maxPerPage := 50
	cases := []struct {
		name   string
		change map[string]string
		want   *settings.ChangeError
	}{
		{"an undeclared key", map[string]string{"titles": "Field Notes", "open": "false"},
			&settings.ChangeError{Kind: settings.KindUnknown, Key: "titles"}},
		{"a key the environment sets", map[string]string{"open": "false", "per_page": "60"},
			&settings.ChangeError{Kind: settings.KindLocked, Key: "per_page", Env: "GOPHENBERG_PLUGIN_NOTES__PER_PAGE"}},
		{"a value its field rejects", map[string]string{"title": "Field Notes", "open": "maybe"},
			&settings.ChangeError{Kind: settings.KindInvalid, Key: "open", Env: "GOPHENBERG_PLUGIN_NOTES__OPEN",
				Reason: settings.ReasonNotFlag}},
		{"a secret", map[string]string{"api_key": knownSecret},
			&settings.ChangeError{Kind: settings.KindInvalid, Key: "api_key", Env: "GOPHENBERG_PLUGIN_NOTES__API_KEY",
				Reason: settings.ReasonEnvironmentOnly}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			set, _ := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__PER_PAGE": "25"})

			err := set.Save(t.Context(), failingStore{}, "notes", c.change)

			if got, _ := err.(*settings.ChangeError); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Save(%v) = %v, want the change error %+v as the schema answers it", c.change, err, *c.want)
			}
		})
	}
	t.Run("a value past its bound", func(t *testing.T) {
		t.Parallel()

		set, _ := notesSet(nil)

		err := set.Save(t.Context(), failingStore{}, "notes", map[string]string{"per_page": "60"})

		want := &settings.ChangeError{Kind: settings.KindInvalid, Key: "per_page", Env: "GOPHENBERG_PLUGIN_NOTES__PER_PAGE",
			Reason: settings.ReasonAboveMax, Max: &maxPerPage}
		if got, _ := err.(*settings.ChangeError); !reflect.DeepEqual(got, want) {
			t.Errorf("Save(per_page=60) = %v, want the change error %+v with the max", err, *want)
		}
	})
}

func TestAStoreErrorComesBackAsItIsAndSwapsNothing(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(nil)
	notes := set.For("notes")

	err := set.Save(t.Context(), failingStore{}, "notes", map[string]string{"title": "Field Notes"})

	if err != errUnreachable {
		t.Errorf("Save over a failing store = %v, want %v as the store answered it", err, errUnreachable)
	}
	if got := notes.Text("title"); got != "Notes" {
		t.Errorf("notes reads %q for title after a failed save, want the default Notes", got)
	}
}

func TestASaveSwapsTheNewValueInAndKeepsThePluginsOtherSavedValues(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__OPEN": "true"})
	store := memoryStoreOf(t, valuesByPlugin{"notes": {"per_page": "25"}})
	must(t, set.Load(t.Context(), store))
	notes := set.For("notes")

	must(t, set.Save(t.Context(), unreadableStore{store}, "notes", map[string]string{"title": "Field Notes", "tags": ""}))
	must(t, set.Save(t.Context(), unreadableStore{store}, "notes", map[string]string{"keep_for": "2h"}))

	want := []string{"Field Notes", "25", "true", "2h0m0s", "newest", "[]", ""}
	if got := readings(notes); !slices.Equal(got, want) {
		t.Errorf("the reader lent before the saves reads %q, want %q", got, want)
	}
	wantContents := valuesByPlugin{"notes": {"per_page": "25", "title": "Field Notes", "tags": "", "keep_for": "2h"}}
	if got := storeContents(t, store); !reflect.DeepEqual(got, wantContents) {
		t.Errorf("the store holds %v, want %v", got, wantContents)
	}
}

func TestALockedFieldSavesNothing(t *testing.T) {
	t.Parallel()

	set, _ := notesSet(map[string]string{"GOPHENBERG_PLUGIN_NOTES__TITLE": "Trail Log"})
	store := memoryStoreOf(t, valuesByPlugin{"notes": nil})

	err := set.Save(t.Context(), store, "notes", map[string]string{"title": "Field Notes", "per_page": "25"})

	var changeError *settings.ChangeError
	if !errors.As(err, &changeError) || changeError.Kind != settings.KindLocked {
		t.Errorf("Save(title) under its variable = %v, want a locked change error", err)
	}
	if got := storeContents(t, store); !reflect.DeepEqual(got, valuesByPlugin{}) {
		t.Errorf("the store holds %v after a locked save, want nothing saved", got)
	}
	if got := set.For("notes").Text("title"); got != "Trail Log" {
		t.Errorf("notes reads %q for title, want Trail Log from its variable", got)
	}
}

func TestSavesAtOnceAllLandWithNoValuesLost(t *testing.T) {
	t.Parallel()

	settingsByPlugin := map[string][]wire.Setting{"notes": notesDeclared(), "feed": feedSettings()}
	changes := []change{
		{"notes", map[string]string{"title": "Field Notes"}},
		{"notes", map[string]string{"per_page": "25"}},
		{"feed", map[string]string{"per_page": "30"}},
	}
	for round := range 200 {
		set, _ := setOver(settingsByPlugin, nil)
		saveAtOnce(t, set, memoryStoreOf(t, valuesByPlugin{"notes": nil, "feed": nil}), changes)

		got := fmt.Sprintf("%s %d %d", set.For("notes").Text("title"), set.For("notes").Count("per_page"),
			set.For("feed").Count("per_page"))
		if got != "Field Notes 25 30" {
			t.Fatalf("round %d reads %q after the saves at once, want every save landed as Field Notes 25 30", round, got)
		}
	}
}

func TestASaveHeldInOneSetLeavesAnotherSetFreeToLoadAndSave(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	blockedSet, _ := notesSet(nil)
	otherSet, _ := notesSet(nil)
	changeStarts, release := make(chan struct{}), make(chan struct{})
	slowStore := blockingStore{
		MemoryStore: memoryStoreOf(t, valuesByPlugin{"notes": nil}), changeStarts: changeStarts, release: release,
	}
	store := memoryStoreOf(t, valuesByPlugin{"notes": nil})
	blockedSave, otherSaves := make(chan error, 1), make(chan error, 1)
	go func() {
		blockedSave <- blockedSet.Save(ctx, slowStore, "notes", map[string]string{"title": "Field Notes"})
	}()
	<-changeStarts

	go func() {
		loadErr := otherSet.Load(ctx, store)
		otherSaves <- errors.Join(loadErr, otherSet.Save(ctx, store, "notes", map[string]string{"title": "Trail Log"}))
	}()
	otherErr, isInTime := resultBeforeTimeout(otherSaves)
	close(release)
	if !isInTime {
		t.Errorf("another set's load and save waited %s on a save held in one set's store, want each set to wait on its "+
			"own saves only", saveTimeout)
		otherErr = <-otherSaves
	}

	noSaveError(t, errors.Join(otherErr, <-blockedSave))
	got := blockedSet.For("notes").Text("title") + ", " + otherSet.For("notes").Text("title")
	if got != "Field Notes, Trail Log" {
		t.Errorf("the two sets read %q for title, want Field Notes, Trail Log as each saved", got)
	}
}
