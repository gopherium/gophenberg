// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
)

// isRejectedWithCode reports whether the error carries the code and names the field and group title in its details.
func isRejectedWithCode(err error, code, field, groupTitle string) bool {
	errorCode, _ := content.CodeOf(err)
	details, _ := content.DetailsOf(err)
	return errorCode == code && details["field"] == field && details["group"] == groupTitle
}

// wineRules places a group on the wine type.
func wineRules() content.Rules {
	return content.Rules{{{Source: content.ScreenContentType, Operator: content.OperatorIs, Value: "wine"}}}
}

// wineDefinition returns the wine type as a file declares it.
func wineDefinition() definitions.TypeDefinition {
	return definitions.TypeDefinition{
		Key: "wine", SingularLabel: "Wine", PluralLabel: "Wines", RouteWord: "wines",
		RevisionCap: 20, PageKind: "single", Active: true,
	}
}

// wineSite returns the planning site with a wine type and a group holding a relation pointing at wines.
func wineSite(t *testing.T) *content.Registry {
	t.Helper()
	registry := planningSite(t)
	wine, err := content.NewType("wine", "Wine", "Wines", "wines")
	if err != nil {
		t.Fatalf("NewType(wine) error = %v, want nil", err)
	}
	if _, err := registry.Create(t.Context(), wine); err != nil {
		t.Fatalf("Create(wine) error = %v, want nil", err)
	}
	recipeGroup(t, registry, "recipe-links", "Recipe links", content.Field{
		Key: "wine-pairing", Label: "Wine pairing", Kind: content.FieldKindRelation, RelatesTo: "wine",
	})
	return registry
}

// notingSite returns the planning site with a group on recipes holding a wine note.
func notingSite(t *testing.T) *content.Registry {
	t.Helper()
	registry := planningSite(t)
	recipeGroup(t, registry, "recipe-links", "Recipe links", content.Field{
		Key: "wine-note", Label: "Wine note", Kind: content.FieldKindText,
	})
	return registry
}

// withoutWine returns the file with the wine type left out.
func withoutWine(envelope definitions.Envelope) definitions.Envelope {
	envelope.Types = slices.DeleteFunc(envelope.Types, func(d definitions.TypeDefinition) bool {
		return d.Key == "wine"
	})
	return envelope
}

// rebuiltFile returns the site's export with the links group dropped and its wine note standing in a new group.
func rebuiltFile(t *testing.T, registry *content.Registry) definitions.Envelope {
	t.Helper()
	envelope := exported(t, registry)
	envelope.Groups = slices.DeleteFunc(envelope.Groups, func(g definitions.GroupDefinition) bool {
		return g.Key == "recipe-links"
	})
	envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
		Key: "recipe-pairs", Title: "Recipe pairs", Active: true, Location: recipeRules(),
		Fields: []definitions.FieldDefinition{{Key: "wine-note", Label: "Wine note", Kind: "text"}},
	})
	return envelope
}

func TestApplyRejectsADeclaredReaderOfAMoveNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	recipeDetails := groupNamed(t, envelope, "recipe-details")
	movedField := *declaredIn(t, recipeDetails, "cook-time")
	leftOut(recipeDetails, "cook-time")
	looseEnds := groupNamed(t, envelope, "loose-ends")
	looseEnds.Title = "Odds and ends"
	looseEnds.Fields = append(looseEnds.Fields, movedField, definitions.FieldDefinition{
		Key: "serving", Label: "Serving", Kind: "text", Settings: readingWhenSet("cook-time"),
	})

	_, err := definitions.Apply(t.Context(), registry, importing(envelope))

	if !isRejectedWhileRead(err, "cook-time", "serving") {
		t.Errorf("Apply() error = %v, want the held back cook time named as read by serving", err)
	}
	storedLooseEnds, _ := storedGroup(t, registry, "loose-ends")
	if storedLooseEnds.Title != "Loose ends" || len(storedLooseEnds.Fields) != 0 {
		t.Errorf("the loose ends group = %+v, want the rejected import to have written nothing", storedLooseEnds)
	}
}

func TestApplyRejectsADeclaredReaderInsideASectionOfAMoveNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	envelope := exported(t, registry)
	section := declaredIn(t, groupNamed(t, envelope, "recipe-details"), "steps")
	movedSubFields := section.Fields
	section.Fields = nil
	looseEnds := groupNamed(t, envelope, "loose-ends")
	looseEnds.Fields = append(looseEnds.Fields, definitions.FieldDefinition{
		Key: "steps", Label: "Steps", Kind: "section",
		Fields: append(movedSubFields, definitions.FieldDefinition{
			Key: "tip", Label: "Tip", Kind: "text", Settings: readingWhenSet("note"),
		}),
	})

	_, err := definitions.Apply(t.Context(), registry, importing(envelope))

	if !isRejectedWhileRead(err, "note", "tip") {
		t.Errorf("Apply() error = %v, want the held back note named as read by the tip beside it", err)
	}
	if _, isStored := storedField(t, registry, "loose-ends", "steps"); isStored {
		t.Errorf("the loose ends group holds a steps section, want the rejected import to have written nothing")
	}
}

func TestApplyRejectsADeclaredBacklinksReadingAMoveNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := pairingSite(t)
	envelope := exported(t, registry)
	recipeLinks := groupNamed(t, envelope, "recipe-links")
	movedField := *declaredIn(t, recipeLinks, "pairs-with")
	leftOut(recipeLinks, "pairs-with")
	envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
		Key: "recipe-pairs", Title: "Recipe pairs", Active: true, Location: recipeRules(),
		Fields: []definitions.FieldDefinition{movedField, {
			Key: "paired-from", Label: "Paired from", Kind: "backlinks",
			Settings: map[string]any{
				content.SettingSourceGroup: "recipe-pairs", content.SettingSourceField: []any{"pairs-with"},
			},
		}},
	})

	_, err := definitions.Apply(t.Context(), registry, importing(envelope))

	if !isRejectedWhileRead(err, "pairs-with", "paired-from") {
		t.Errorf("Apply() error = %v, want the held back relation named as read by the backlinks", err)
	}
	if _, isStored := storedGroup(t, registry, "recipe-pairs"); isStored {
		t.Errorf("the recipe pairs group stands, want the rejected import to have written nothing")
	}
}

func TestApplyRejectsATakenTypeARelationItKeepsStillPointsAt(t *testing.T) {
	t.Parallel()

	registry := wineSite(t)
	envelope := withoutWine(exported(t, registry))
	groupNamed(t, envelope, "recipe-details").Title = "Recipe facts"

	_, err := definitions.Apply(t.Context(), registry, definitions.Import{
		Envelope: envelope, Confirm: []definitions.DefinitionKey{{Subject: "type", Key: "wine"}},
	})

	if !isRejectedWithCode(err, "type_targeted", "wine-pairing", "Recipe links") {
		t.Errorf("Apply() error = %v, want the wine type kept while the wine pairing points at it", err)
	}
	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	if storedRecipeDetails.Title != "Recipe details" {
		t.Errorf("the recipe group is titled %q, want the rejected import to have written nothing", storedRecipeDetails.Title)
	}
}

func TestApplyRejectsATakenTypeARelationInAKeptGroupStillPointsAt(t *testing.T) {
	t.Parallel()

	registry := wineSite(t)
	envelope := withoutWine(exported(t, registry))
	envelope.Groups = slices.DeleteFunc(envelope.Groups, func(g definitions.GroupDefinition) bool {
		return g.Key == "recipe-links"
	})
	groupNamed(t, envelope, "recipe-details").Title = "Recipe facts"

	_, err := definitions.Apply(t.Context(), registry, definitions.Import{
		Envelope: envelope, Confirm: []definitions.DefinitionKey{{Subject: "type", Key: "wine"}},
	})

	if !isRejectedWithCode(err, "type_targeted", "wine-pairing", "Recipe links") {
		t.Errorf("Apply() error = %v, want the wine type kept while the unremoved group points at it", err)
	}
	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	if storedRecipeDetails.Title != "Recipe details" {
		t.Errorf("the recipe group is titled %q, want the rejected import to have written nothing", storedRecipeDetails.Title)
	}
}

func TestApplyMovesABacklinksGroupToTheTypeItsRelationNowPointsAt(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, wineDefinition())
	groupNamed(t, envelope, "recipe-backlinks").Location = wineRules()
	declaredIn(t, groupNamed(t, envelope, "recipe-links"), "pairs-with").RelatesTo = "wine"

	applied(t, registry, importConfirmingFields(envelope, "recipe-links", "pairs-with"))

	storedRecipeBacklinks, _ := storedGroup(t, registry, "recipe-backlinks")
	if !storedRecipeBacklinks.Location.Equal(wineRules()) {
		t.Errorf("the backlinks group is placed by %v, want it moved to wines", storedRecipeBacklinks.Location)
	}
	relation, _ := storedField(t, registry, "recipe-links", "pairs-with")
	if relation.RelatesTo != "wine" {
		t.Errorf("pairs-with points at %q, want the file's wine target standing", relation.RelatesTo)
	}
}

func TestApplyMovesABacklinksGroupAndPointsItAtARelationOnItsNewType(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, wineDefinition())
	recipeBacklinks := groupNamed(t, envelope, "recipe-backlinks")
	recipeBacklinks.Location = wineRules()
	declaredIn(t, recipeBacklinks, "linked-from").Settings = map[string]any{
		content.SettingSourceGroup: "wine-links", content.SettingSourceField: []any{"goes-with"},
	}
	envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
		Key: "wine-links", Title: "Wine links", Active: true, Location: recipeRules(),
		Fields: []definitions.FieldDefinition{{
			Key: "goes-with", Label: "Goes with", Kind: "relation", RelatesTo: "wine",
		}},
	})

	applied(t, registry, importing(envelope))

	reader, _ := storedField(t, registry, "recipe-backlinks", "linked-from")
	if got := content.SourceGroupOf(reader); got != "wine-links" {
		t.Errorf("the backlinks reads the group %q, want the wine links it was pointed at", got)
	}
}

func TestApplyMovesABacklinksGroupWhileTakingItsBacklinksAway(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, wineDefinition())
	recipeBacklinks := groupNamed(t, envelope, "recipe-backlinks")
	recipeBacklinks.Location = wineRules()
	leftOut(recipeBacklinks, "linked-from")

	applied(t, registry, importConfirmingFields(envelope, "recipe-backlinks", "linked-from"))

	storedRecipeBacklinks, _ := storedGroup(t, registry, "recipe-backlinks")
	if !storedRecipeBacklinks.Location.Equal(wineRules()) || len(storedRecipeBacklinks.Fields) != 0 {
		t.Errorf("the backlinks group = %+v, want it moved to wines with the backlinks taken away", storedRecipeBacklinks)
	}
}

func TestApplyKeepsABacklinksWhoseRemovalNobodyConfirmedWhileRetitlingItsGroup(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	recipeBacklinks := groupNamed(t, envelope, "recipe-backlinks")
	recipeBacklinks.Title = "Recipe mentions"
	leftOut(recipeBacklinks, "linked-from")

	outcome := applied(t, registry, importing(envelope))

	storedRecipeBacklinks, _ := storedGroup(t, registry, "recipe-backlinks")
	if storedRecipeBacklinks.Title != "Recipe mentions" || len(storedRecipeBacklinks.Fields) != 1 {
		t.Errorf("the backlinks group = %+v, want it retitled with the unconfirmed removal left undone",
			storedRecipeBacklinks)
	}
	if !named(outcome.Skipped, "field", "linked-from") {
		t.Errorf("skipped = %+v, want the unconfirmed removal named there", outcome.Skipped)
	}
}

func TestApplyRejectsABacklinksGroupMovedAheadOfAReplacementNobodyConfirmed(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, wineDefinition())
	groupNamed(t, envelope, "recipe-backlinks").Location = wineRules()
	declaredIn(t, groupNamed(t, envelope, "recipe-links"), "pairs-with").RelatesTo = "wine"

	_, err := definitions.Apply(t.Context(), registry, importing(envelope))

	if code, _ := content.CodeOf(err); code != "backlinks_source_elsewhere" {
		t.Errorf("Apply() error = %v, want the backlinks kept on the type its relation points at", err)
	}
	if _, err := registry.ByKey(t.Context(), "wine"); err == nil {
		t.Errorf("ByKey(wine) found the type, want the rejected import to have written nothing")
	}
}

func TestApplyStandsAFieldInANewGroupWhileTakingItsOldGroupAway(t *testing.T) {
	t.Parallel()

	registry := notingSite(t)

	outcome := applied(t, registry, importConfirmingGroup(rebuiltFile(t, registry), "recipe-links"))

	if _, isStored := storedField(t, registry, "recipe-pairs", "wine-note"); !isStored {
		t.Errorf("the recipe pairs group holds no wine note, want it standing once the old group went")
	}
	if _, isStored := storedGroup(t, registry, "recipe-links"); isStored {
		t.Errorf("the recipe links group stands, want the confirmed delete to have taken it")
	}
	if !named(outcome.Applied, "group", "recipe-links") {
		t.Errorf("applied = %+v, want the group removal named there", outcome.Applied)
	}
}

func TestApplyRejectsAFieldAKeptGroupStillHoldsBeforeWritingAnything(t *testing.T) {
	t.Parallel()

	registry := notingSite(t)

	_, err := definitions.Apply(t.Context(), registry, importing(rebuiltFile(t, registry)))

	if !isRejectedWithCode(err, "field_taken", "wine-note", "Recipe links") {
		t.Errorf("Apply() error = %v, want the wine note rejected while the unremoved group holds it", err)
	}
	if _, isStored := storedGroup(t, registry, "recipe-pairs"); isStored {
		t.Errorf("the recipe pairs group stands, want the rejected import to have written nothing")
	}
}
