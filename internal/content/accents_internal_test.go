// SPDX-License-Identifier: Apache-2.0

package content

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func TestLetterFoldsHoldEveryLatinLetterThatDoesNotDecompose(t *testing.T) {
	t.Parallel()

	for r := rune(0x00C0); r <= 0x017F; r++ {
		if !unicode.IsLower(r) || norm.NFD.String(string(r)) != string(r) {
			continue
		}
		if _, ok := letterFolds[r]; !ok {
			t.Errorf("letterFolds has no plain spelling for %q (%U)", r, r)
		}
	}
}

// letterFoldRow is one letter the shared letter folds fixture spells in ASCII.
type letterFoldRow struct {
	Letter string `json:"letter"`
	ASCII  string `json:"ascii"`
}

func TestLetterFoldsMatchTheSharedFixture(t *testing.T) {
	t.Parallel()

	fixtureJSON, err := os.ReadFile(filepath.Join("testdata", "letterfolds.json"))
	if err != nil {
		t.Fatalf("reading the fixture: %v", err)
	}
	var fixture struct {
		Folds []letterFoldRow `json:"folds"`
	}
	if err := json.Unmarshal(fixtureJSON, &fixture); err != nil {
		t.Fatalf("decoding the fixture: %v", err)
	}
	fixtureFolds := map[string]string{}
	for _, row := range fixture.Folds {
		fixtureFolds[row.Letter] = row.ASCII
	}
	tableFolds := map[string]string{}
	for letter, ascii := range letterFolds {
		tableFolds[string(letter)] = ascii
	}
	if !maps.Equal(tableFolds, fixtureFolds) {
		t.Errorf("letterFolds = %v, want the fixture's %v", tableFolds, fixtureFolds)
	}
}

func TestFoldAccentsLowercasesItsInput(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in   string
		want string
	}{
		"capital ligature and stroke": {in: "\U000000C6R\U000000D8", want: "aero"},
		"capital stroked l":           {in: "\U00000141odz", want: "lodz"},
		"capital sharp s":             {in: "STRA\U00001E9EE", want: "strasse"},
	}

	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			if got := FoldAccents(tc.in); got != tc.want {
				t.Errorf("FoldAccents(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestFoldAccentsReadsAnApostropheAsPartOfTheWord(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in   string
		want string
	}{
		"apostrophe and mark after latin dropped":       {in: "cafe'\U00001DC0", want: "cafe'"},
		"curly apostrophe and mark after latin dropped": {in: "don\U00002019\U00000301t", want: "don\U00002019t"},
		"apostrophe and mark after devanagari kept":     {in: "\U00000939'\U0000093F", want: "\U00000939'\U0000093F"},
	}

	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			if got := FoldAccents(tc.in); got != tc.want {
				t.Errorf("FoldAccents(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
