// SPDX-License-Identifier: Apache-2.0

package definitions

import (
	"errors"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
)

func TestImportRefusesADerivedRouteWordAnotherTypeHolds(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		key       string
		label     string
		wantKey   string
		wantLabel string
		word      string
		stored    []content.Type
		declared  []TypeDefinition
	}{
		{
			name: "site type", key: "chapter", label: "Recipes",
			wantKey: "chapter", wantLabel: "Recipes", word: "recipes",
			stored: []content.Type{{Key: "recipe", RouteWord: "recipes"}},
		},
		{
			name: "plugin type", key: "chapter", label: "Recipes",
			wantKey: "chapter", wantLabel: "Recipes", word: "recipes",
			stored: []content.Type{{Key: "recipe", RouteWord: "recipes", Origin: "recipes"}},
		},
		{
			name: "trimmed label", key: "chapter", label: " Recipes ",
			wantKey: "chapter", wantLabel: "Recipes", word: "recipes",
			stored: []content.Type{{Key: "recipe", RouteWord: "recipes"}},
		},
		{
			name: "key fallback", key: "chapter", label: "Страницы",
			wantKey: "chapter", wantLabel: "Страницы", word: "chapter",
			stored: []content.Type{{Key: "other", RouteWord: "chapter"}},
		},
		{
			name: "later declaration", key: "chapter", label: "Recipes",
			wantKey: "chapter", wantLabel: "Recipes", word: "recipes",
			declared: []TypeDefinition{{
				Key: "recipe", SingularLabel: "Recipe", PluralLabel: "Recipes",
				RouteWord: "recipes", PageKind: "single", Active: true,
			}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			declaration := TypeDefinition{
				Key: test.key, SingularLabel: "Chapter", PluralLabel: test.label,
				PageKind: "single", Default: true, Active: true,
			}
			declarations := append([]TypeDefinition{declaration}, test.declared...)
			err := validateTypes(declarations, test.stored)
			if !errors.Is(err, content.ErrRouteWordTaken) {
				t.Errorf("validateTypes() error = %v, want %v", err, content.ErrRouteWordTaken)
			}
			if code, _ := content.CodeOf(err); code != "derived_route_word_taken" {
				t.Errorf("code = %q, want derived_route_word_taken", code)
			}
			details, _ := content.DetailsOf(err)
			if details["type"] != test.wantKey || details["name"] != test.wantLabel || details["word"] != test.word {
				t.Errorf("details = %v, want type %q, name %q, word %q", details, test.wantKey, test.wantLabel, test.word)
			}
		})
	}
}

func TestImportNamesTheTypeWhoseLabelGivesAMalformedWord(t *testing.T) {
	t.Parallel()

	page := declaredType(content.PageWord, "3D Pages", "", true)
	err := validateTypes([]TypeDefinition{page}, []content.Type{wordlessRoot})

	if !errors.Is(err, content.ErrInvalidRouteWord) {
		t.Fatalf("validateTypes() error = %v, want %v", err, content.ErrInvalidRouteWord)
	}
	if code, _ := content.CodeOf(err); code != derivedWordMalformed {
		t.Errorf("code = %q, want %s", code, derivedWordMalformed)
	}
	const word = "3d-pages"
	details, _ := content.DetailsOf(err)
	if details["type"] != page.Key || details["name"] != page.PluralLabel || details["word"] != word {
		t.Errorf("details = %v, want type %q, name %q, word %q", details, page.Key, page.PluralLabel, word)
	}
}

func TestImportAllowsADerivedWordTheKeptRootDoesNotUse(t *testing.T) {
	t.Parallel()

	stored := []content.Type{{Key: "post", Default: true}}
	declared := []TypeDefinition{
		{Key: "post", SingularLabel: "Post", PluralLabel: "Posts", RouteWord: "posts", PageKind: "single", Active: true},
		{Key: "chapter", SingularLabel: "Chapter", PluralLabel: "Posts", PageKind: "single", Default: true, Active: true},
	}
	if err := validateTypes(declared, stored); err != nil {
		t.Errorf("validateTypes() error = %v, want the site's root kept without claiming posts", err)
	}
}
