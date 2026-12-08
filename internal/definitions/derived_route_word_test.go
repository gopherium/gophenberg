// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
)

func TestImportRejectsADerivedWordBeforeRemovingGroups(t *testing.T) {
	t.Parallel()

	bookTypes := []definitions.TypeDefinition{{
		Key: "book", SingularLabel: "Book", PluralLabel: "Books", RouteWord: "books",
		PageKind: "single", Active: true,
	}}
	for _, test := range []struct {
		name               string
		label              string
		word               string
		typesBeforeChapter []definitions.TypeDefinition
		typesAfterChapter  []definitions.TypeDefinition
	}{
		{name: "site", label: "Recipes", word: "recipes"},
		{name: "file before", label: "Books", word: "books", typesBeforeChapter: bookTypes},
		{name: "file after", label: "Books", word: "books", typesAfterChapter: bookTypes},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			registry := planningSite(t)
			storedDefinitionsBefore := exported(t, registry)
			envelope := exported(t, registry)
			for i := range envelope.Types {
				if envelope.Types[i].Key == content.TypePost {
					envelope.Types[i].Default, envelope.Types[i].RouteWord = false, "posts"
				}
			}
			chapterType := definitions.TypeDefinition{
				Key: "chapter", SingularLabel: "Chapter", PluralLabel: test.label,
				PageKind: "single", Default: true, Active: true,
			}
			envelope.Types = slices.Concat(
				envelope.Types, test.typesBeforeChapter, []definitions.TypeDefinition{chapterType}, test.typesAfterChapter,
			)
			envelope.Groups = nil
			request := definitions.Import{
				Envelope: envelope,
				Confirm:  []definitions.DefinitionKey{{Subject: "group", Key: "recipe-details"}},
			}

			_, compareErr := definitions.Compare(t.Context(), registry, envelope)
			_, applyErr := definitions.Apply(t.Context(), registry, request)
			for call, err := range map[string]error{"Compare": compareErr, "Apply": applyErr} {
				if !errors.Is(err, content.ErrRouteWordTaken) {
					t.Errorf("%s() error = %v, want %v", call, err, content.ErrRouteWordTaken)
				}
				namesTheDerivedWord(t, call, err, "derived_route_word_taken", test.label, test.word)
			}
			storedDefinitionsAfter := exported(t, registry)
			if !reflect.DeepEqual(storedDefinitionsBefore, storedDefinitionsAfter) {
				t.Errorf(
					"rejected import changed stored definitions: before=%+v after=%+v",
					storedDefinitionsBefore, storedDefinitionsAfter,
				)
			}
		})
	}
}

func TestImportCanUseAWordAnEarlierTypeReleases(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		switch envelope.Types[i].Key {
		case content.TypePost:
			envelope.Types[i].Default, envelope.Types[i].RouteWord = false, "posts"
		case "recipe":
			envelope.Types[i].RouteWord = "meals"
		}
	}
	envelope.Types = append(envelope.Types, definitions.TypeDefinition{
		Key: "chapter", SingularLabel: "Chapter", PluralLabel: "Recipes",
		PageKind: "single", Default: true, Active: true,
	})
	compared(t, registry, envelope)
	applied(t, registry, importing(envelope))
	held, err := registry.ByKey(t.Context(), "chapter")
	if err != nil || held.RouteWord != "recipes" || held.Default {
		t.Errorf("new type = %+v, error = %v, want the released word beside the root", held, err)
	}
}
