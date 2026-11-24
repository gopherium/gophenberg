// SPDX-License-Identifier: Apache-2.0

package pluginsettingstest

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
)

// storeCases are the checks over reading and changing the values saved for each plugin.
var storeCases = []Case{
	{"NothingSavedReadsAsAnEmptyMap", nothingSavedReadsAsAnEmptyMap},
	{"AChangeSavesAndReadsBack", aChangeSavesAndReadsBack},
	{"ChangeSeesWhatWasHeld", changeSeesWhatWasHeld},
	{"ASecondChangeReplacesOneValueAndKeepsTheOthers", aSecondChangeReplacesOneValueAndKeepsTheOthers},
	{"AnErrorFromChangeSavesNothingAndComesBackAsItIs", anErrorFromChangeSavesNothingAndComesBackAsItIs},
	{"TwoPluginsStayApart", twoPluginsStayApart},
	{"AnEmptyValueIsKept", anEmptyValueIsKept},
	{"AChangeForAnIDWithNoRecordAnswersErrNoRecordAndSavesNothing", aChangeForAnIDWithNoRecordAnswersErrNoRecord},
	{"ChangeIsHandedACopyOfWhatWasHeld", changeIsHandedACopyOfWhatWasHeld},
	{"SavedAnswersACopyOfWhatIsKept", savedAnswersACopyOfWhatIsKept},
}

// byPlugin is every saved value, keyed by plugin id and then by setting key.
type byPlugin = map[string]map[string]string

// answering returns a change that ignores what was held and answers values.
func answering(values map[string]string) func(map[string]string) (map[string]string, error) {
	return func(map[string]string) (map[string]string, error) {
		return values, nil
	}
}

// mustAdd adds a plugin record for id, failing the case when the hook fails.
func mustAdd(t testing.TB, s Stores, id string) {
	t.Helper()
	if err := s.AddRecord(t.Context(), id); err != nil {
		t.Fatalf("adding the plugin record %s: %v", id, err)
	}
}

// mustChange runs change over plugin id's saved values, failing the case on any error.
func mustChange(t testing.TB, s Stores, id string, change func(map[string]string) (map[string]string, error)) {
	t.Helper()
	if err := s.Store.Change(t.Context(), id, change); err != nil {
		t.Fatalf("Change(%s) error = %v", id, err)
	}
}

// mustRead returns every saved value, failing the case when the read fails.
func mustRead(t testing.TB, s Stores) byPlugin {
	t.Helper()
	saved, err := s.Store.Saved(t.Context())
	if err != nil {
		t.Fatalf("Saved() error = %v", err)
	}
	return saved
}

// heldBy returns the values a change of plugin id is handed, the change answering nothing.
func heldBy(t testing.TB, s Stores, id string) map[string]string {
	t.Helper()
	var held map[string]string
	mustChange(t, s, id, func(values map[string]string) (map[string]string, error) {
		held = values
		return nil, nil
	})
	return held
}

// wantEqual fails the case unless got equals want, a nil map never equal to an empty one.
func wantEqual(t testing.TB, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

// wantSaved fails the case unless one read of the store answers exactly want.
func wantSaved(t testing.TB, s Stores, want byPlugin) {
	t.Helper()
	wantEqual(t, "Saved()", mustRead(t, s), want)
}

// wantSame fails the case unless err is the very error change answered.
func wantSame(t testing.TB, err, answered error) {
	t.Helper()
	if err != answered {
		t.Errorf("Change() error = %v, want %v as change answered it", err, answered)
	}
}

// wantNoRecord fails the case unless err marks a plugin id with no record.
func wantNoRecord(t testing.TB, err error) {
	t.Helper()
	if !errors.Is(err, pluginsettings.ErrNoRecord) {
		t.Errorf("Change() error = %v, want ErrNoRecord", err)
	}
}

// nothingSavedReadsAsAnEmptyMap reads a store that holds a plugin record and no value as an empty map.
func nothingSavedReadsAsAnEmptyMap(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")

	wantSaved(t, s, byPlugin{})
}

// aChangeSavesAndReadsBack saves each value a change answers and reads them back.
func aChangeSavesAndReadsBack(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")

	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes", "per_page": "20"}))

	wantSaved(t, s, byPlugin{"notes": {"title": "Field Notes", "per_page": "20"}})
}

// changeSeesWhatWasHeld hands change an empty map while nothing is held and the saved values once some are.
func changeSeesWhatWasHeld(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	wantEqual(t, "the values held before any save", heldBy(t, s, "notes"), map[string]string{})

	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes", "per_page": "20"}))

	wantEqual(t, "the values held after a save", heldBy(t, s, "notes"),
		map[string]string{"title": "Field Notes", "per_page": "20"})
}

// aSecondChangeReplacesOneValueAndKeepsTheOthers replaces a held value, adds a new one and keeps the rest.
func aSecondChangeReplacesOneValueAndKeepsTheOthers(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes", "per_page": "20"}))

	mustChange(t, s, "notes", answering(map[string]string{"title": "Trail Log", "order": "oldest"}))

	wantSaved(t, s, byPlugin{"notes": {"title": "Trail Log", "per_page": "20", "order": "oldest"}})
}

// anErrorFromChangeSavesNothingAndComesBackAsItIs drops what a failing change answers and returns its error.
func anErrorFromChangeSavesNothingAndComesBackAsItIs(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes"}))
	rejected := errors.New("the change was rejected")

	err := s.Store.Change(t.Context(), "notes", func(map[string]string) (map[string]string, error) {
		return map[string]string{"title": "Trail Log", "per_page": "20"}, rejected
	})

	wantSame(t, err, rejected)
	wantSaved(t, s, byPlugin{"notes": {"title": "Field Notes"}})
}

// twoPluginsStayApart keeps one plugin's values out of another's, even under the same key.
func twoPluginsStayApart(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	mustAdd(t, s, "gallery")

	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes"}))
	mustChange(t, s, "gallery", answering(map[string]string{"title": "Trail Log", "per_page": "20"}))

	wantEqual(t, "the values held for notes", heldBy(t, s, "notes"), map[string]string{"title": "Field Notes"})
	wantSaved(t, s, byPlugin{"notes": {"title": "Field Notes"}, "gallery": {"title": "Trail Log", "per_page": "20"}})
}

// anEmptyValueIsKept saves an empty value as it is, both over a held value and under a new key.
func anEmptyValueIsKept(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes"}))

	mustChange(t, s, "notes", answering(map[string]string{"title": "", "order": ""}))

	wantSaved(t, s, byPlugin{"notes": {"title": "", "order": ""}})
}

// aChangeForAnIDWithNoRecordAnswersErrNoRecord answers ErrNoRecord for a plugin id no record has and saves nothing.
func aChangeForAnIDWithNoRecordAnswersErrNoRecord(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")

	err := s.Store.Change(t.Context(), "gallery", answering(map[string]string{"title": "Trail Log"}))

	wantNoRecord(t, err)
	wantSaved(t, s, byPlugin{})
}

// changeIsHandedACopyOfWhatWasHeld saves nothing a change does to the map it is handed.
func changeIsHandedACopyOfWhatWasHeld(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes"}))

	mustChange(t, s, "notes", func(held map[string]string) (map[string]string, error) {
		clear(held)
		return nil, nil
	})

	wantSaved(t, s, byPlugin{"notes": {"title": "Field Notes"}})
}

// savedAnswersACopyOfWhatIsKept keeps every value whatever is done to the map a read answers.
func savedAnswersACopyOfWhatIsKept(t *testing.T, s Stores) {
	mustAdd(t, s, "notes")
	mustChange(t, s, "notes", answering(map[string]string{"title": "Field Notes"}))

	read := mustRead(t, s)
	clear(read["notes"])
	clear(read)

	wantSaved(t, s, byPlugin{"notes": {"title": "Field Notes"}})
}
