// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
)

// readingWhenSet returns the settings showing a field once the source holds a value.
func readingWhenSet(source string) map[string]any {
	return map[string]any{content.SettingConditions: content.ConditionsSetting(
		content.Rules{{{Source: source, Operator: content.OperatorNotEmpty, Value: ""}}},
	)}
}

// readingSite returns the planning site with a serving field shown once the cook time holds a value.
func readingSite(t *testing.T) *content.Registry {
	t.Helper()
	registry := planningSite(t)
	recipe, _ := storedGroup(t, registry, "recipe-details")
	if _, err := registry.CreateFieldInGroup(t.Context(), recipe.ID, content.Field{
		Key: "serving", Label: "Serving", Kind: content.FieldKindText, Settings: readingWhenSet("cook-time"),
	}); err != nil {
		t.Fatalf("CreateFieldInGroup(serving) error = %v, want nil", err)
	}
	return registry
}

// recipeGroup stores an active group on recipes under the key and the title, holding the fields in order.
func recipeGroup(t *testing.T, registry *content.Registry, key, title string, fields ...content.Field) {
	t.Helper()
	created, err := registry.CreateGroup(t.Context(), content.Group{
		Key: key, Title: title, Location: recipeRules(), Active: true,
	})
	if err != nil {
		t.Fatalf("CreateGroup(%s) error = %v, want nil", key, err)
	}
	for _, f := range fields {
		if _, err := registry.CreateFieldInGroup(t.Context(), created.ID, f); err != nil {
			t.Fatalf("CreateFieldInGroup(%s) error = %v, want nil", f.Key, err)
		}
	}
}

// pairingSite returns the planning site with a group holding a relation between recipes.
func pairingSite(t *testing.T) *content.Registry {
	t.Helper()
	registry := planningSite(t)
	recipeGroup(t, registry, "recipe-links", "Recipe links", content.Field{
		Key: "pairs-with", Label: "Pairs with", Kind: content.FieldKindRelation, RelatesTo: "recipe",
	})
	return registry
}

// linkingSite returns the pairing site with a second group holding a backlinks reading the relation.
func linkingSite(t *testing.T) *content.Registry {
	t.Helper()
	registry := pairingSite(t)
	recipeGroup(t, registry, "recipe-backlinks", "Recipe backlinks", content.Field{
		Key: "linked-from", Label: "Linked from", Kind: content.FieldKindBacklinks,
		Settings: map[string]any{
			content.SettingSourceGroup: "recipe-links", content.SettingSourceField: []any{"pairs-with"},
		},
	})
	return registry
}

// leftOut takes the named fields out of the envelope's group.
func leftOut(group *definitions.GroupDefinition, keys ...string) {
	group.Fields = slices.DeleteFunc(group.Fields, func(f definitions.FieldDefinition) bool {
		return slices.Contains(keys, f.Key)
	})
}

// declaredIn returns the envelope's field the group holds under the key, failing the test when it holds none.
func declaredIn(t *testing.T, group *definitions.GroupDefinition, key string) *definitions.FieldDefinition {
	t.Helper()
	for i := range group.Fields {
		if group.Fields[i].Key == key {
			return &group.Fields[i]
		}
	}
	t.Fatalf("the envelope's group %q holds no field %q", group.Key, key)
	return nil
}

// importConfirmingFields returns the import confirming the loss of every dotted path the group names.
func importConfirmingFields(envelope definitions.Envelope, group string, paths ...string) definitions.Import {
	request := definitions.Import{Envelope: envelope}
	for _, path := range paths {
		request.Confirm = append(request.Confirm, definitions.DefinitionKey{Subject: "field", Key: path, Group: group})
	}
	return request
}

// isRejectedWhileRead reports whether the error rejects taking the field away while the reader reads it.
func isRejectedWhileRead(err error, field, reader string) bool {
	var contentErr *content.Error
	return errors.Is(err, content.ErrFieldReferenced) && errors.As(err, &contentErr) &&
		contentErr.Held["field"] == field && contentErr.Held["by"] == reader
}

func TestApplyTakesAwayAFieldAndTheSiblingReadingIt(t *testing.T) {
	t.Parallel()

	registry := readingSite(t)
	envelope := exported(t, registry)
	leftOut(groupNamed(t, envelope, "recipe-details"), "cook-time", "serving")

	applied(t, registry, importConfirmingFields(envelope, "recipe-details", "cook-time", "serving"))

	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	if keys := keysOfFields(storedRecipeDetails.Fields); !slices.Equal(keys, []string{"steps"}) {
		t.Errorf("recipe-details holds %v, want the field and its reader both taken away", keys)
	}
}

func TestApplyRejectsAKeptReaderBeforeWritingAnything(t *testing.T) {
	t.Parallel()

	registry := readingSite(t)
	envelope := exported(t, registry)
	recipeDetails := groupNamed(t, envelope, "recipe-details")
	recipeDetails.Title = "Recipe notes"
	leftOut(recipeDetails, "cook-time", "serving")

	_, err := definitions.Apply(t.Context(), registry, importConfirmingFields(envelope, "recipe-details", "cook-time"))

	if !isRejectedWhileRead(err, "cook-time", "serving") {
		t.Errorf("Apply() error = %v, want cook-time kept while serving still reads it", err)
	}
	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	if storedRecipeDetails.Title != "Recipe details" {
		t.Errorf("the recipe group is titled %q, want the rejected import to have written nothing", storedRecipeDetails.Title)
	}
}

func TestApplyRejectsAReaderWhoseMoveWasDeclined(t *testing.T) {
	t.Parallel()

	registry := readingSite(t)
	envelope := exported(t, registry)
	recipeDetails := groupNamed(t, envelope, "recipe-details")
	recipeDetails.Title = "Recipe notes"
	movedField := *declaredIn(t, recipeDetails, "serving")
	movedField.Settings = nil
	leftOut(recipeDetails, "cook-time", "serving")
	looseEnds := groupNamed(t, envelope, "loose-ends")
	looseEnds.Fields = append(looseEnds.Fields, movedField)

	_, err := definitions.Apply(t.Context(), registry, importConfirmingFields(envelope, "recipe-details", "cook-time"))

	if !isRejectedWhileRead(err, "cook-time", "serving") {
		t.Errorf("Apply() error = %v, want cook-time kept while the unmoved serving reads it", err)
	}
	storedRecipeDetails, _ := storedGroup(t, registry, "recipe-details")
	if storedRecipeDetails.Title != "Recipe details" {
		t.Errorf("the recipe group is titled %q, want the rejected import to have written nothing", storedRecipeDetails.Title)
	}
}

func TestApplyMovesAFieldItsSiblingStopsReading(t *testing.T) {
	t.Parallel()

	registry := readingSite(t)
	envelope := exported(t, registry)
	recipeDetails := groupNamed(t, envelope, "recipe-details")
	movedField := *declaredIn(t, recipeDetails, "cook-time")
	leftOut(recipeDetails, "cook-time")
	declaredIn(t, recipeDetails, "serving").Settings = nil
	looseEnds := groupNamed(t, envelope, "loose-ends")
	looseEnds.Fields = append(looseEnds.Fields, movedField)

	applied(t, registry, importConfirmingFields(envelope, "recipe-details", "cook-time"))

	if _, isStored := storedField(t, registry, "loose-ends", "cook-time"); !isStored {
		t.Errorf("the loose ends group holds no cook time field, want it moved in")
	}
	reader, _ := storedField(t, registry, "recipe-details", "serving")
	if rules := content.ConditionsOf(reader); len(rules) != 0 {
		t.Errorf("ConditionsOf(serving) = %v, want the rule the file cleared gone", rules)
	}
}

func TestApplyReplacesAFieldItsSiblingKeepsReading(t *testing.T) {
	t.Parallel()

	registry := readingSite(t)
	envelope := exported(t, registry)
	declaredIn(t, groupNamed(t, envelope, "recipe-details"), "cook-time").Kind = "number"

	applied(t, registry, importConfirmingFields(envelope, "recipe-details", "cook-time"))

	storedCookTime, _ := storedField(t, registry, "recipe-details", "cook-time")
	if storedCookTime.Kind != content.FieldKindNumber {
		t.Errorf("the cook time field is a %q, want the file's number standing", storedCookTime.Kind)
	}
	reader, _ := storedField(t, registry, "recipe-details", "serving")
	if rules := content.ConditionsOf(reader); len(rules) != 1 {
		t.Errorf("ConditionsOf(serving) = %v, want the rule reading the replaced field kept", rules)
	}
}

func TestApplyTakesAwayASubFieldAndTheRowSiblingReadingIt(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	steps, _ := storedField(t, registry, "recipe-details", "steps")
	if _, err := registry.CreateSubField(t.Context(), steps.ID, content.Field{
		Key: "tip", Label: "Tip", Kind: content.FieldKindText, Settings: readingWhenSet("note"),
	}); err != nil {
		t.Fatalf("CreateSubField(tip) error = %v, want nil", err)
	}
	envelope := exported(t, registry)
	declaredIn(t, groupNamed(t, envelope, "recipe-details"), "steps").Fields = nil

	applied(t, registry, importConfirmingFields(envelope, "recipe-details", "steps.note", "steps.tip"))

	stepsAfterImport, _ := storedField(t, registry, "recipe-details", "steps")
	if len(stepsAfterImport.Fields) != 0 {
		t.Errorf("the steps section holds %v, want the sub field and its reader both taken away",
			keysOfFields(stepsAfterImport.Fields))
	}
}

func TestApplyReplacesASubFieldItsRowSiblingKeepsReading(t *testing.T) {
	t.Parallel()

	registry := planningSite(t)
	steps, _ := storedField(t, registry, "recipe-details", "steps")
	if _, err := registry.CreateSubField(t.Context(), steps.ID, content.Field{
		Key: "tip", Label: "Tip", Kind: content.FieldKindText, Settings: readingWhenSet("note"),
	}); err != nil {
		t.Fatalf("CreateSubField(tip) error = %v, want nil", err)
	}
	envelope := exported(t, registry)
	section := declaredIn(t, groupNamed(t, envelope, "recipe-details"), "steps")
	for i := range section.Fields {
		if section.Fields[i].Key == "note" {
			section.Fields[i].Kind = "number"
		}
	}

	applied(t, registry, importConfirmingFields(envelope, "recipe-details", "steps.note"))

	stepsAfterImport, _ := storedField(t, registry, "recipe-details", "steps")
	kinds := make([]content.FieldKind, 0, len(stepsAfterImport.Fields))
	for _, f := range stepsAfterImport.Fields {
		kinds = append(kinds, f.Kind)
	}
	if !slices.Contains(kinds, content.FieldKindNumber) || len(kinds) != 2 {
		t.Errorf("the steps section holds kinds %v, want the number note beside the tip reading it", kinds)
	}
	tip := fieldNamed(t, content.Group{Fields: stepsAfterImport.Fields}, "tip")
	if rules := content.ConditionsOf(tip); len(rules) != 1 || rules[0][0].Source != "note" {
		t.Errorf("ConditionsOf(tip) = %v, want the rule reading the replaced note kept", rules)
	}
}

func TestApplyRejectsABacklinksWhoseGroupRemovalWasDeclined(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	recipeLinks := groupNamed(t, envelope, "recipe-links")
	recipeLinks.Title = "Recipe pairings"
	leftOut(recipeLinks, "pairs-with")
	envelope.Groups = slices.DeleteFunc(envelope.Groups, func(g definitions.GroupDefinition) bool {
		return g.Key == "recipe-backlinks"
	})

	_, err := definitions.Apply(t.Context(), registry, importConfirmingFields(envelope, "recipe-links", "pairs-with"))

	if !isRejectedWhileRead(err, "pairs-with", "linked-from") {
		t.Errorf("Apply() error = %v, want the relation kept while the unremoved group's backlinks reads it", err)
	}
	storedRecipeLinks, _ := storedGroup(t, registry, "recipe-links")
	if storedRecipeLinks.Title != "Recipe links" {
		t.Errorf("the links group is titled %q, want the rejected import to have written nothing", storedRecipeLinks.Title)
	}
}

func TestApplyTakesAwayARelationGroupAndTheBacklinksGroupReadingIt(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	envelope.Groups = slices.DeleteFunc(envelope.Groups, func(g definitions.GroupDefinition) bool {
		return g.Key == "recipe-links" || g.Key == "recipe-backlinks"
	})

	applied(t, registry, definitions.Import{
		Envelope: envelope,
		Confirm: []definitions.DefinitionKey{
			{Subject: "group", Key: "recipe-links"},
			{Subject: "group", Key: "recipe-backlinks"},
		},
	})

	if keys := keysOfGroups(t, registry); !slices.Equal(keys, []string{"recipe-details", "loose-ends"}) {
		t.Errorf("the site holds the groups %v, want both linking groups taken away", keys)
	}
}

func TestApplyRejectsAKeptBacklinksBeforeWritingAnything(t *testing.T) {
	t.Parallel()

	registry := linkingSite(t)
	envelope := exported(t, registry)
	envelope.Groups = slices.DeleteFunc(envelope.Groups, func(g definitions.GroupDefinition) bool {
		return g.Key == "recipe-links"
	})
	recipeBacklinks := groupNamed(t, envelope, "recipe-backlinks")
	recipeBacklinks.Title = "Recipe mentions"
	leftOut(recipeBacklinks, "linked-from")

	_, err := definitions.Apply(t.Context(), registry, definitions.Import{
		Envelope: envelope,
		Confirm:  []definitions.DefinitionKey{{Subject: "group", Key: "recipe-links"}},
	})

	if !isRejectedWhileRead(err, "pairs-with", "linked-from") {
		t.Errorf("Apply() error = %v, want the relation kept while the backlinks reads it", err)
	}
	storedRecipeBacklinks, _ := storedGroup(t, registry, "recipe-backlinks")
	if storedRecipeBacklinks.Title != "Recipe backlinks" {
		t.Errorf("the backlinks group is titled %q, want the rejected import to have written nothing",
			storedRecipeBacklinks.Title)
	}
}

func TestApplyTakesAwayASectionAndTheBacklinksReadingARelationInsideIt(t *testing.T) {
	t.Parallel()

	registry := sectionLinkingSite(t)
	envelope := exported(t, registry)
	leftOut(groupNamed(t, envelope, "recipe-details"), "steps")
	leftOut(groupNamed(t, envelope, "loose-ends"), "linked-from")

	applied(t, registry, definitions.Import{
		Envelope: envelope,
		Confirm: []definitions.DefinitionKey{
			{Subject: "field", Key: "steps", Group: "recipe-details"},
			{Subject: "field", Key: "linked-from", Group: "loose-ends"},
		},
	})

	if _, isStored := storedField(t, registry, "recipe-details", "steps"); isStored {
		t.Errorf("the steps section stands, want it taken away with the backlinks reading inside it")
	}
	if _, isStored := storedField(t, registry, "loose-ends", "linked-from"); isStored {
		t.Errorf("the linked from field stands, want it taken away with the section it reads into")
	}
}

// sectionLinkingSite returns the planning site with a relation inside the steps section and a backlinks reading it.
func sectionLinkingSite(t *testing.T) *content.Registry {
	t.Helper()
	registry := planningSite(t)
	steps, _ := storedField(t, registry, "recipe-details", "steps")
	if _, err := registry.CreateSubField(t.Context(), steps.ID, content.Field{
		Key: "pairs-with", Label: "Pairs with", Kind: content.FieldKindRelation, RelatesTo: "recipe",
	}); err != nil {
		t.Fatalf("CreateSubField(pairs-with) error = %v, want nil", err)
	}
	loose, _ := storedGroup(t, registry, "loose-ends")
	loose.Location = recipeRules()
	if _, err := registry.UpdateGroup(t.Context(), loose); err != nil {
		t.Fatalf("UpdateGroup(loose-ends) error = %v, want nil", err)
	}
	if _, err := registry.CreateFieldInGroup(t.Context(), loose.ID, content.Field{
		Key: "linked-from", Label: "Linked from", Kind: content.FieldKindBacklinks,
		Settings: map[string]any{
			content.SettingSourceGroup: "recipe-details", content.SettingSourceField: []any{"steps", "pairs-with"},
		},
	}); err != nil {
		t.Fatalf("CreateFieldInGroup(linked-from) error = %v, want nil", err)
	}
	return registry
}

func TestApplyRejectsABacklinksLeftReadingARelationTakenFromASection(t *testing.T) {
	t.Parallel()

	registry := sectionLinkingSite(t)
	envelope := exported(t, registry)
	section := declaredIn(t, groupNamed(t, envelope, "recipe-details"), "steps")
	section.Fields = slices.DeleteFunc(section.Fields, func(f definitions.FieldDefinition) bool {
		return f.Key == "pairs-with"
	})
	leftOut(groupNamed(t, envelope, "loose-ends"), "linked-from")

	_, err := definitions.Apply(t.Context(), registry,
		importConfirmingFields(envelope, "recipe-details", "steps.pairs-with"))

	if !isRejectedWhileRead(err, "pairs-with", "linked-from") {
		t.Errorf("Apply() error = %v, want the relation kept while the backlinks reads it", err)
	}
}
