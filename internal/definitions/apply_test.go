// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/postgres"
)

// applied performs the import against the registry, failing the test when it is refused.
func applied(t *testing.T, registry *content.Registry, asked definitions.Import) definitions.Outcome {
	t.Helper()
	outcome, err := definitions.Apply(t.Context(), registry, asked)
	if err != nil {
		t.Fatalf("Apply() error = %v, want nil", err)
	}
	return outcome
}

// importing returns the envelope as an import confirming nothing.
func importing(envelope definitions.Envelope) definitions.Import {
	return definitions.Import{Envelope: envelope}
}

// storedGroup returns the stored group carrying the key, reporting false when none does.
func storedGroup(t *testing.T, registry *content.Registry, key string) (content.Group, bool) {
	t.Helper()
	groups, err := registry.Groups(t.Context())
	if err != nil {
		t.Fatalf("Groups() error = %v, want nil", err)
	}
	for _, held := range groups {
		if held.Key == key {
			return held, true
		}
	}
	return content.Group{}, false
}

// storedField returns the field the group holds under the key, reporting false when it holds none.
func storedField(t *testing.T, registry *content.Registry, group, key string) (content.Field, bool) {
	t.Helper()
	held, found := storedGroup(t, registry, group)
	if !found {
		return content.Field{}, false
	}
	for _, f := range held.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return content.Field{}, false
}

// named reports whether the changes hold one for the subject and key.
func named(changes []definitions.Change, subject, key string) bool {
	for _, held := range changes {
		if held.Subject == subject && held.Key == key {
			return true
		}
	}
	return false
}

func TestApplyChangesNothingForTheSitesOwnExport(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)

	outcome := applied(t, registry, importing(envelope))

	if len(outcome.Applied) != 0 || len(outcome.Skipped) != 0 {
		t.Fatalf("outcome = %+v, want an export of the site to change nothing", outcome)
	}
	if plan := compared(t, registry, exported(t, registry)); len(plan.Changes) != 0 {
		t.Errorf("plan after applying = %+v, want the site standing as it was", plan.Changes)
	}
}

func TestApplyChangesNothingForTheOwnExportOfASiteReadingInsideASection(t *testing.T) {
	t.Parallel()

	registry := sectionLinkingSite(t)

	outcome := applied(t, registry, importing(exported(t, registry)))

	if len(outcome.Applied) != 0 || len(outcome.Skipped) != 0 {
		t.Fatalf("outcome = %+v, want an export of the site to change nothing", outcome)
	}
}

func TestApplyAddsTheTypeGroupAndFieldsAFileBrings(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, definitions.TypeDefinition{
		Key: "event", SingularLabel: "Event", PluralLabel: "Events", RouteWord: "events",
		RevisionCap: 20, PageKind: "single", Active: true,
	})
	envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
		Key: "event-details", Title: "Event details", Active: true,
		Location: content.Rules{{{
			Source: content.ScreenContentType, Operator: content.OperatorIs, Value: "event",
		}}},
		Fields: []definitions.FieldDefinition{
			{Key: "venue", Label: "Venue", Kind: "text"},
			{Key: "schedule", Label: "Schedule", Kind: "section", Fields: []definitions.FieldDefinition{
				{Key: "doors", Label: "Doors", Kind: "date"},
			}},
		},
	})

	outcome := applied(t, registry, importing(envelope))

	if len(outcome.Skipped) != 0 {
		t.Errorf("skipped = %+v, want nothing left undone", outcome.Skipped)
	}
	if _, err := registry.ByKey(t.Context(), "event"); err != nil {
		t.Errorf("ByKey(event) error = %v, want the type the file brought", err)
	}
	if _, found := storedField(t, registry, "event-details", "venue"); !found {
		t.Errorf("the venue field is missing, want it stored in the event group")
	}
	section, found := storedField(t, registry, "event-details", "schedule")
	if !found || len(section.Fields) != 1 || section.Fields[0].Key != "doors" {
		t.Errorf("the schedule section = %+v, %v, want it holding the doors field", section, found)
	}
}

func TestApplyCarriesADescriptionOntoAStoredType(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].Description = new("Plates from the garden.")
		}
	}

	applied(t, registry, importing(envelope))

	recipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil || recipe.Description != "Plates from the garden." {
		t.Errorf("the recipe type = %+v, %v, want the description the file named", recipe, err)
	}
}

func TestApplyClearsTheDescriptionAFileEmpties(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].Description = new("")
		}
	}

	applied(t, registry, importing(envelope))

	recipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil || recipe.Description != "" {
		t.Errorf("the recipe type = %+v, %v, want the description cleared", recipe, err)
	}
}

func TestApplyKeepsTheDescriptionAnOlderFileLeavesOut(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		envelope.Types[i].Description = nil
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].PluralLabel = "Dishes"
		}
	}

	applied(t, registry, importing(envelope))

	recipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil || recipe.PluralLabel != "Dishes" {
		t.Fatalf("the recipe type = %+v, %v, want the new label carried", recipe, err)
	}
	if recipe.Description != "Dishes from the kitchen." {
		t.Errorf("Description = %q, want the stored one kept", recipe.Description)
	}
}

func TestApplyStoresTheDescriptionOfATypeAFileBrings(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, definitions.TypeDefinition{
		Key: "wine", SingularLabel: "Wine", PluralLabel: "Wines", RouteWord: "wines",
		PageKind: "single", Active: true, Description: new("Bottles from the cellar."),
	})

	applied(t, registry, importing(envelope))

	wine, err := registry.ByKey(t.Context(), "wine")
	if err != nil || wine.Description != "Bottles from the cellar." {
		t.Errorf("the wine type = %+v, %v, want the description the file brought", wine, err)
	}
}

func TestApplyLeavesBehindADeleteNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	envelope.Groups = envelope.Groups[:0]

	outcome := applied(t, registry, importing(envelope))

	if !named(outcome.Skipped, "group", "recipe-details") {
		t.Errorf("skipped = %+v, want the unconfirmed delete named there", outcome.Skipped)
	}
	if _, isStored := storedGroup(t, registry, "recipe-details"); !isStored {
		t.Errorf("the recipe group is gone, want an import to take nothing away unasked")
	}
}

func TestApplyTakesAwayWhatTheAdminConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	envelope.Groups = envelope.Groups[:0]

	outcome := applied(t, registry, definitions.Import{
		Envelope: envelope,
		Confirm: []definitions.DefinitionKey{
			{Subject: "group", Key: "recipe-details"},
			{Subject: "group", Key: "loose-ends"},
		},
	})

	if len(outcome.Skipped) != 0 {
		t.Errorf("skipped = %+v, want both confirmed deletes done", outcome.Skipped)
	}
	if _, isStored := storedGroup(t, registry, "recipe-details"); isStored {
		t.Errorf("the recipe group stands, want the confirmed delete to have taken it")
	}
}

func TestApplyTakesAwayAConfirmedGroupListedAfterADeleteNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	envelope.Groups = envelope.Groups[:0]

	outcome := applied(t, registry, importConfirmingGroup(envelope, "loose-ends"))

	if _, isStored := storedGroup(t, registry, "loose-ends"); isStored {
		t.Errorf("the loose ends group stands, want the confirmed delete to have taken it")
	}
	if _, isStored := storedGroup(t, registry, "recipe-details"); !isStored {
		t.Errorf("the recipe group is gone, want the unconfirmed delete left undone")
	}
	if !named(outcome.Applied, "group", "loose-ends") {
		t.Errorf("applied = %+v, want the confirmed delete named there", outcome.Applied)
	}
}

func TestApplyTakesAwayAConfirmedFieldListedAfterARemovalNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	recipeDetails := groupNamed(t, envelope, "recipe-details")
	recipeDetails.Fields = recipeDetails.Fields[:0]

	outcome := applied(t, registry, definitions.Import{
		Envelope: envelope,
		Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "steps", Group: "recipe-details"}},
	})

	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	if fieldKeys := keysOfFields(storedRecipeDetails.Fields); !slices.Equal(fieldKeys, []string{"cook-time"}) {
		t.Errorf("recipe-details holds %v, want only cook-time once the confirmed steps is taken away", fieldKeys)
	}
	if !named(outcome.Applied, "field", "steps") {
		t.Errorf("applied = %+v, want the confirmed removal named there", outcome.Applied)
	}
}

func TestApplyTakesAwayAConfirmedFieldOthersStandAfter(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	recipeDetails := groupNamed(t, envelope, "recipe-details")
	recipeDetails.Fields = recipeDetails.Fields[1:]

	applied(t, registry, definitions.Import{
		Envelope: envelope,
		Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "cook-time", Group: "recipe-details"}},
	})

	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	fieldKeys := make([]string, 0, len(storedRecipeDetails.Fields))
	for _, field := range storedRecipeDetails.Fields {
		fieldKeys = append(fieldKeys, field.Key)
	}
	if !slices.Equal(fieldKeys, []string{"steps"}) {
		t.Errorf("recipe-details holds %v, want only steps once cook-time is taken away", fieldKeys)
	}
}

func TestApplyReplacesAFieldWhoseKindChanged(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	groupNamed(t, envelope, "recipe-details").Fields[0].Kind = "number"

	applied(t, registry, definitions.Import{
		Envelope: envelope,
		Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "cook-time", Group: "recipe-details"}},
	})

	storedCookTime, isStored := storedField(t, registry, "recipe-details", "cook-time")
	if !isStored || storedCookTime.Kind != content.FieldKindNumber {
		t.Errorf("the cook time field = %+v, %v, want it standing under its new kind", storedCookTime, isStored)
	}
}

func TestApplyLeavesAReplacementNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	groupNamed(t, envelope, "recipe-details").Fields[0].Kind = "number"

	outcome := applied(t, registry, importing(envelope))

	storedCookTime, isStored := storedField(t, registry, "recipe-details", "cook-time")
	if !isStored || storedCookTime.Kind != content.FieldKindText {
		t.Errorf("the cook time field = %+v, %v, want the stored kind kept", storedCookTime, isStored)
	}
	if !named(outcome.Skipped, "field", "cook-time") {
		t.Errorf("skipped = %+v, want the unconfirmed replacement named there", outcome.Skipped)
	}
}

func TestApplyCarriesALabelOntoAStoredField(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	group := groupNamed(t, envelope, "recipe-details")
	group.Title = "Recipe facts"
	group.Fields[0].Label = "Time in the oven"
	group.Fields[1].Fields[0].Label = "Remark"

	applied(t, registry, importing(envelope))

	held, found := storedGroup(t, registry, "recipe-details")
	if !found || held.Title != "Recipe facts" {
		t.Errorf("the recipe group = %+v, %v, want the carried title", held, found)
	}
	field, found := storedField(t, registry, "recipe-details", "cook-time")
	if !found || field.Label != "Time in the oven" {
		t.Errorf("the cook time field = %+v, %v, want the carried label", field, found)
	}
	section, _ := storedField(t, registry, "recipe-details", "steps")
	if len(section.Fields) != 1 || section.Fields[0].Label != "Remark" {
		t.Errorf("the steps section = %+v, want the carried label on the field inside it", section.Fields)
	}
}

func TestApplyRunsTwiceAndAsksForNothingTheSecondTime(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, definitions.TypeDefinition{
		Key: "event", SingularLabel: "Event", PluralLabel: "Events", RouteWord: "events",
		RevisionCap: 20, PageKind: "single", Active: true,
	})
	envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
		Key: "event-details", Title: "Event details", Active: true,
		Location: content.Rules{{{
			Source: content.ScreenContentType, Operator: content.OperatorIs, Value: "event",
		}}},
		Fields: []definitions.FieldDefinition{{Key: "venue", Label: "Venue", Kind: "text"}},
	})

	applied(t, registry, importing(envelope))
	outcome := applied(t, registry, importing(envelope))

	if len(outcome.Applied) != 0 {
		t.Errorf("the second run applied %+v, want a file already stored to ask for nothing", outcome.Applied)
	}
}

func TestApplyLeavesTheRootWhereTheSiteHasIt(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].Default, envelope.Types[i].RouteWord = true, ""
			envelope.Types[i].SingularLabel = "Dish"
		}
		if envelope.Types[i].Key == content.TypePost {
			envelope.Types[i].Default, envelope.Types[i].RouteWord = false, "posts"
		}
	}
	storedPost, err := registry.ByKey(t.Context(), content.TypePost)
	if err != nil {
		t.Fatalf("ByKey(post) error = %v, want nil", err)
	}
	storedRecipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil {
		t.Fatalf("ByKey(recipe) error = %v, want nil", err)
	}

	outcome := applied(t, registry, importing(envelope))

	if !named(outcome.Skipped, "type", "recipe") {
		t.Errorf("skipped = %+v, want the root move left for the types screen", outcome.Skipped)
	}
	post, err := registry.ByKey(t.Context(), content.TypePost)
	if err != nil || !post.Default {
		t.Errorf("the post type = %+v, %v, want it still holding the root", post, err)
	}
	stampKept(t, registry, storedPost)
	recipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil || recipe.SingularLabel != "Dish" || recipe.UpdatedAt.Equal(storedRecipe.UpdatedAt) {
		t.Errorf("the recipe type = %+v, %v, want its label carried even so under a new stamp", recipe, err)
	}
}

func TestApplyCarriesARouteWordChangeWithoutKeepingTheRootOrTheNesting(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].RouteWord = "dishes"
		}
	}

	outcome := applied(t, registry, importing(envelope))

	if len(outcome.Skipped) != 0 {
		t.Errorf("skipped = %+v, want a route word change to leave nothing undone", outcome.Skipped)
	}
	recipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil || recipe.RouteWord != "dishes" || recipe.Hierarchical {
		t.Errorf("the recipe type = %+v, %v, want the new route word carried and the type left flat", recipe, err)
	}
}

func TestApplyRestsATypeTheFileRests(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].Active = false
		}
	}

	applied(t, registry, importing(envelope))

	recipe, err := registry.ByKey(t.Context(), "recipe")
	if err != nil || recipe.Active {
		t.Errorf("the recipe type = %+v, %v, want it resting as the file says", recipe, err)
	}
}

func TestApplyLeavesTheRootWhenTheFileOnlyTakesItFromTheRootType(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	for i := range envelope.Types {
		if envelope.Types[i].Key == content.TypePost {
			envelope.Types[i].Default, envelope.Types[i].RouteWord = false, "posts"
		}
	}
	stored, err := registry.ByKey(t.Context(), content.TypePost)
	if err != nil {
		t.Fatalf("ByKey(post) error = %v, want nil", err)
	}

	outcome := applied(t, registry, importing(envelope))

	kept := slices.ContainsFunc(outcome.Skipped, func(held definitions.Change) bool {
		return held.Subject == "type" && held.Key == content.TypePost && held.Reason == definitions.ReasonRootKept
	})
	if !kept {
		t.Errorf("skipped = %+v, want the post type named with the root kept", outcome.Skipped)
	}
	post, err := registry.ByKey(t.Context(), content.TypePost)
	if err != nil || !post.Default {
		t.Errorf("the post type = %+v, %v, want it still holding the root", post, err)
	}
	stampKept(t, registry, stored)
}

func TestApplyRefusesAFileTouchingWhatAPluginDeclared(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	declared(t, registrar)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	_, err := definitions.Apply(t.Context(), registry, importing(definitions.Envelope{
		Format: definitions.Format,
		Groups: []definitions.GroupDefinition{{Key: "event-details", Title: "Event details"}},
	}))

	if !errors.Is(err, content.ErrDefinitionReadOnly) {
		t.Errorf("Apply() error = %v, want %v", err, content.ErrDefinitionReadOnly)
	}
}
