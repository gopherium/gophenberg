// SPDX-License-Identifier: Apache-2.0

package content_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
)

func TestDerivedRouteWordReservedNamesTheTypeAndTheWord(t *testing.T) {
	t.Parallel()

	err := content.DerivedRouteWordReserved(content.Type{Key: "media", PluralLabel: "3D Files", RouteWord: "media"})

	if !errors.Is(err, content.ErrRouteWordReserved) {
		t.Errorf("error = %v, want it to carry %v", err, content.ErrRouteWordReserved)
	}
	if code, _ := content.CodeOf(err); code != "derived_route_word_reserved" {
		t.Errorf("code = %q, want derived_route_word_reserved", code)
	}
	held, _ := content.DetailsOf(err)
	if held["type"] != "media" || held["name"] != "3D Files" || held["word"] != "media" {
		t.Errorf("details = %v, want the type media, the name 3D Files and the word media named", held)
	}
	if !strings.Contains(err.Error(), `"3D Files" would answer under "media"`) {
		t.Errorf("message = %q, want it to name the type and the word", err.Error())
	}
}

func TestDerivedRouteWordTakenNamesTheTypeAndTheWord(t *testing.T) {
	t.Parallel()

	err := content.DerivedRouteWordTaken(content.Type{Key: "chapter", PluralLabel: "Recipes", RouteWord: "recipes"})

	if !errors.Is(err, content.ErrRouteWordTaken) {
		t.Errorf("error = %v, want it to carry %v", err, content.ErrRouteWordTaken)
	}
	if code, _ := content.CodeOf(err); code != "derived_route_word_taken" {
		t.Errorf("code = %q, want derived_route_word_taken", code)
	}
	held, _ := content.DetailsOf(err)
	if held["type"] != "chapter" || held["name"] != "Recipes" || held["word"] != "recipes" {
		t.Errorf("details = %v, want the type chapter, the name Recipes and the word recipes named", held)
	}
	if want := `content: route word taken: "Recipes" would answer under "recipes"`; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}

func TestDerivedRouteWordMalformedNamesTheTypeAndTheWord(t *testing.T) {
	t.Parallel()

	page := content.Type{Key: content.PageWord, PluralLabel: "3D Pages", RouteWord: "3d-pages"}
	err := content.DerivedRouteWordMalformed(page)

	if !errors.Is(err, content.ErrInvalidRouteWord) {
		t.Errorf("error = %v, want it to carry %v", err, content.ErrInvalidRouteWord)
	}
	if code, _ := content.CodeOf(err); code != "derived_route_word_malformed" {
		t.Errorf("code = %q, want derived_route_word_malformed", code)
	}
	details, _ := content.DetailsOf(err)
	if details["type"] != page.Key || details["name"] != page.PluralLabel || details["word"] != page.RouteWord {
		t.Errorf("details = %v, want type %q, name %q, word %q", details, page.Key, page.PluralLabel, page.RouteWord)
	}
	if want := `content: invalid route word: "3D Pages" would answer under "3d-pages"`; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}

func TestDerivedRouteWordErrorNamesTheWordOnlyWhenItCausedTheFailure(t *testing.T) {
	t.Parallel()

	page := content.Type{Key: "page", PluralLabel: "Pages", RouteWord: "pages"}
	tests := map[string]struct{ cause, want error }{
		"a reserved word":  {content.ErrRouteWordReserved, content.DerivedRouteWordReserved(page)},
		"a taken word":     {content.ErrRouteWordTaken, content.DerivedRouteWordTaken(page)},
		"a malformed word": {content.ErrInvalidRouteWord, content.DerivedRouteWordMalformed(page)},
		"another failure":  {content.ErrInvalidLabel, content.ErrInvalidLabel},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := content.DerivedRouteWordError(page, test.cause); !reflect.DeepEqual(got, test.want) {
				t.Errorf("error = %v, want %v", got, test.want)
			}
		})
	}
}

func TestStatedRouteWordTakenNamesTheTypeAndTheWord(t *testing.T) {
	t.Parallel()

	err := content.StatedRouteWordTaken(content.Type{Key: "chapter", PluralLabel: "Chapters", RouteWord: "recipes"})

	if !errors.Is(err, content.ErrRouteWordTaken) {
		t.Errorf("error = %v, want it to carry %v", err, content.ErrRouteWordTaken)
	}
	if code, _ := content.CodeOf(err); code != "stated_route_word_taken" {
		t.Errorf("code = %q, want stated_route_word_taken", code)
	}
	held, _ := content.DetailsOf(err)
	if held["type"] != "chapter" || held["name"] != "Chapters" || held["word"] != "recipes" {
		t.Errorf("details = %v, want the type chapter, the name Chapters and the word recipes named", held)
	}
	if want := `content: route word taken: "Chapters" would answer under "recipes"`; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}

func TestRegistryRefusesANewTypeClaimingTheRoot(t *testing.T) {
	t.Parallel()

	store := newFakeTypeStore()
	registry := content.NewRegistry(store)
	claimingRoot := carType(t)
	claimingRoot.RouteWord, claimingRoot.Default = "", true

	_, err := registry.Create(t.Context(), claimingRoot)

	if !errors.Is(err, content.ErrRootTaken) {
		t.Fatalf("Create() error = %v, want %v", err, content.ErrRootTaken)
	}
	if errors.Is(err, content.ErrRouteWordTaken) {
		t.Errorf("Create() error = %v, want the root conflict rather than the named word conflict", err)
	}
	if code, named := content.CodeOf(err); named {
		t.Errorf("Create() error code = %q, want the bare conflict the registry raises on a stored type", code)
	}
	if len(store.types) != 1 {
		t.Errorf("the store holds %d types, want the claim refused before it was written", len(store.types))
	}
}
