// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"slices"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
)

// postgresNow returns the present moment cut to the microseconds Postgres keeps.
func postgresNow() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

// stampedSince fails the test for each field whose stamps are not one pair at or after the moment.
func stampedSince(t *testing.T, before time.Time, fields ...content.Field) {
	t.Helper()
	for _, f := range fields {
		if f.CreatedAt.Before(before) || !f.UpdatedAt.Equal(f.CreatedAt) {
			t.Errorf("%s stamps = %v and %v, want one pair stamped at or after %v",
				f.Key, f.CreatedAt, f.UpdatedAt, before)
		}
	}
}

func TestApplyStampsTheFieldsItCreates(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		group         string
		key           string
		subFieldKeys  []string
		importRequest func(t *testing.T, envelope definitions.Envelope) definitions.Import
	}{
		"a field added to a stored group": {
			group: "recipe-details", key: "serves",
			importRequest: func(t *testing.T, envelope definitions.Envelope) definitions.Import {
				recipeDetails := groupNamed(t, envelope, "recipe-details")
				recipeDetails.Fields = append(recipeDetails.Fields, definitions.FieldDefinition{
					Key: "serves", Label: "Serves", Kind: "text",
				})
				return importing(envelope)
			},
		},
		"a section in a group the file brings": {
			group: "wine-details", key: "tasting", subFieldKeys: []string{"nose"},
			importRequest: func(_ *testing.T, envelope definitions.Envelope) definitions.Import {
				envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
					Key: "wine-details", Title: "Wine details", Location: recipeRules(), Active: true,
					Fields: []definitions.FieldDefinition{{
						Key: "tasting", Label: "Tasting", Kind: "section",
						Fields: []definitions.FieldDefinition{{Key: "nose", Label: "Nose", Kind: "text"}},
					}},
				})
				return importing(envelope)
			},
		},
		"a field the file stands anew under another kind": {
			group: "recipe-details", key: "cook-time",
			importRequest: func(t *testing.T, envelope definitions.Envelope) definitions.Import {
				declaredIn(t, groupNamed(t, envelope, "recipe-details"), "cook-time").Kind = "number"
				return importConfirmingFields(envelope, "recipe-details", "cook-time")
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			registry := planningSite(t)
			request := test.importRequest(t, exported(t, registry))
			timeBeforeApply := postgresNow()

			applied(t, registry, request)

			createdField, isStored := storedField(t, registry, test.group, test.key)
			if !isStored {
				t.Fatalf("the %s field is missing, want the one the file brought", test.key)
			}
			if keys := keysOfFields(createdField.Fields); !slices.Equal(keys, test.subFieldKeys) {
				t.Fatalf("the %s field holds %v, want %v", test.key, keys, test.subFieldKeys)
			}
			stampedSince(t, timeBeforeApply, append([]content.Field{createdField}, createdField.Fields...)...)
		})
	}
}
