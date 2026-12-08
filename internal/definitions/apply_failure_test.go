// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/postgres"
)

// definedSite returns a registry over a migrated database already holding the site's recipe definitions.
func definedSite(t *testing.T) (*pgxpool.Pool, *content.Registry) {
	t.Helper()
	pool, _ := declaringPool(t)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))
	siteDefined(t, registry)
	return pool, registry
}

// renameOn plants a trigger that moves a column of the table out from under the next read of it.
func renameOn(t *testing.T, pool *pgxpool.Pool, on, operation, renamed string) {
	t.Helper()
	sabotage(t, pool, "CREATE FUNCTION sabotage_rename() RETURNS trigger AS $$ "+
		"BEGIN ALTER TABLE "+renamed+" RENAME COLUMN title TO retired; RETURN NEW; END $$ LANGUAGE plpgsql")
	sabotage(t, pool, "CREATE TRIGGER sabotage_read AFTER "+operation+" ON "+on+
		" FOR EACH ROW EXECUTE FUNCTION sabotage_rename()")
}

// errTypesUnread is the failure a store answers to a read of the types once a type was written.
var errTypesUnread = errors.New("types unread")

// unlistingStore refuses every read of the types once a type was written.
type unlistingStore struct {
	content.TypeStore
	wrote bool
}

// Update stores the type and refuses every later read of the types.
func (s *unlistingStore) Update(ctx context.Context, t content.Type) (content.Type, error) {
	s.wrote = true
	return s.TypeStore.Update(ctx, t)
}

// List reads the types until one was written, then refuses.
func (s *unlistingStore) List(ctx context.Context) ([]content.Type, error) {
	if s.wrote {
		return nil, errTypesUnread
	}
	return s.TypeStore.List(ctx)
}

// addingEnvelope returns an import bringing a type, a group, a field and a section holding one field.
func addingEnvelope(t *testing.T, registry *content.Registry) definitions.Import {
	t.Helper()
	envelope := exported(t, registry)
	envelope.Types = append(envelope.Types, definitions.TypeDefinition{
		Key: "event", SingularLabel: "Event", PluralLabel: "Events", RouteWord: "events",
		PageKind: "single", Active: true,
	})
	envelope.Groups = append(envelope.Groups, definitions.GroupDefinition{
		Key: "event-details", Title: "Event details", Active: true,
		Fields: []definitions.FieldDefinition{
			{Key: "venue", Label: "Venue", Kind: "text"},
			{Key: "agenda", Label: "Agenda", Kind: "section", Fields: []definitions.FieldDefinition{
				{Key: "slot", Label: "Slot", Kind: "text"},
			}},
		},
	})
	return importing(envelope)
}

func TestApplyReportsEveryWriteTheStoreRejects(t *testing.T) {
	t.Parallel()

	for name, prepareImport := range map[string]func(*testing.T, *pgxpool.Pool, *content.Registry) definitions.Import{
		"a sub field it cannot store": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			request := addingEnvelope(t, registry)
			raiseOn(t, pool, "core.content_fields", "INSERT", "NEW.parent_field_id IS NOT NULL")
			return request
		},
		"a field label it cannot carry": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			groupNamed(t, envelope, "recipe-details").Fields[0].Label = "Time in the oven"
			raiseOn(t, pool, "core.content_fields", "UPDATE", "true")
			return importing(envelope)
		},
		"a sub field label it cannot carry": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			groupNamed(t, envelope, "recipe-details").Fields[1].Fields[0].Label = "Remark"
			raiseOn(t, pool, "core.content_fields", "UPDATE", "NEW.parent_field_id IS NOT NULL")
			return importing(envelope)
		},
		"a field it cannot take away": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			recipeDetails := groupNamed(t, envelope, "recipe-details")
			recipeDetails.Fields = recipeDetails.Fields[1:]
			raiseOn(t, pool, "core.content_fields", "DELETE", "true")
			return definitions.Import{
				Envelope: envelope,
				Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "cook-time", Group: "recipe-details"}},
			}
		},
		"a sub field it cannot take away": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			withoutNote(t, envelope)
			raiseOn(t, pool, "core.content_fields", "DELETE", "OLD.parent_field_id IS NOT NULL")
			return definitions.Import{
				Envelope: envelope,
				Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "steps.note", Group: "recipe-details"}},
			}
		},
		"a field whose kind it cannot replace": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			groupNamed(t, envelope, "recipe-details").Fields[0].Kind = "number"
			raiseOn(t, pool, "core.content_fields", "DELETE", "true")
			return definitions.Import{
				Envelope: envelope,
				Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "cook-time", Group: "recipe-details"}},
			}
		},
		"a field it cannot move out": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			recipeDetails := groupNamed(t, envelope, "recipe-details")
			movedField := recipeDetails.Fields[0]
			recipeDetails.Fields = recipeDetails.Fields[1:]
			looseEnds := groupNamed(t, envelope, "loose-ends")
			looseEnds.Fields = append(looseEnds.Fields, movedField)
			raiseOn(t, pool, "core.content_fields", "DELETE", "true")
			return definitions.Import{
				Envelope: envelope,
				Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "cook-time", Group: "recipe-details"}},
			}
		},
		"a group it cannot take away": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			envelope.Groups = envelope.Groups[:1]
			raiseOn(t, pool, "core.field_groups", "DELETE", "true")
			return definitions.Import{
				Envelope: envelope,
				Confirm:  []definitions.DefinitionKey{{Subject: "group", Key: "loose-ends"}},
			}
		},
		"a field it cannot take away from a group handing the others on": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			rebuilt(t, &envelope)
			leftOut(groupNamed(t, envelope, "recipe-facts"), "steps")
			raiseOn(t, pool, "core.content_fields", "DELETE", "true")
			return importConfirmingGroup(envelope, "recipe-details")
		},
		"a field it cannot move on with its values": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			rebuilt(t, &envelope)
			raiseOn(t, pool, "core.content_fields", "UPDATE", "true")
			return importConfirmingGroup(envelope, "recipe-details")
		},
		"a group it cannot take away once its fields moved on": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			rebuilt(t, &envelope)
			raiseOn(t, pool, "core.field_groups", "DELETE", "true")
			return importConfirmingGroup(envelope, "recipe-details")
		},
		"a type it cannot take away": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			envelope.Groups = envelope.Groups[:0]
			remainingTypes := make([]definitions.TypeDefinition, 0, len(envelope.Types))
			for _, typeDefinition := range envelope.Types {
				if typeDefinition.Key != "recipe" {
					remainingTypes = append(remainingTypes, typeDefinition)
				}
			}
			envelope.Types = remainingTypes
			raiseOn(t, pool, "core.content_types", "DELETE", "true")
			return definitions.Import{Envelope: envelope, Confirm: []definitions.DefinitionKey{
				{Subject: "type", Key: "recipe"},
				{Subject: "group", Key: "recipe-details"},
				{Subject: "group", Key: "loose-ends"},
			}}
		},
		"a group order it cannot store": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			envelope.Groups[0], envelope.Groups[1] = envelope.Groups[1], envelope.Groups[0]
			raiseOn(t, pool, "core.field_groups", "UPDATE", "true")
			return importing(envelope)
		},
		"a field order it cannot store": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			recipeDetails := groupNamed(t, envelope, "recipe-details")
			recipeDetails.Fields[0], recipeDetails.Fields[1] = recipeDetails.Fields[1], recipeDetails.Fields[0]
			raiseOn(t, pool, "core.content_fields", "UPDATE", "true")
			return importing(envelope)
		},
		"an order inside a section it cannot store": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			steps, isStored := storedField(t, registry, "recipe-details", "steps")
			if !isStored {
				t.Fatalf("the steps section is missing from the site")
			}
			if _, err := registry.CreateSubField(t.Context(), steps.ID, content.Field{
				Key: "timing", Label: "Timing", Kind: content.FieldKindText,
			}); err != nil {
				t.Fatalf("CreateSubField() error = %v, want nil", err)
			}
			envelope := exported(t, registry)
			recipeDetails := groupNamed(t, envelope, "recipe-details")
			recipeDetails.Fields[1].Fields[0], recipeDetails.Fields[1].Fields[1] =
				recipeDetails.Fields[1].Fields[1], recipeDetails.Fields[1].Fields[0]
			raiseOn(t, pool, "core.content_fields", "UPDATE", "NEW.parent_field_id IS NOT NULL")
			return importing(envelope)
		},
		"a registry it cannot read at all": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			request := importing(exported(t, registry))
			sabotage(t, pool, "ALTER TABLE core.content_types RENAME COLUMN singular_label TO retired")
			return request
		},
		"a store that moves while it works": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			request := addingEnvelope(t, registry)
			renameOn(t, pool, "core.content_types", "INSERT", "core.field_groups")
			return request
		},
		"a condition it cannot write": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			recipeDetails := groupNamed(t, envelope, "recipe-details")
			recipeDetails.Fields = append(recipeDetails.Fields, conditioned("note", "cook-time"))
			raiseOn(t, pool, "core.content_fields", "UPDATE", "true")
			return importing(envelope)
		},
		"a condition inside a container it cannot write": func(
			t *testing.T, pool *pgxpool.Pool, registry *content.Registry,
		) definitions.Import {
			envelope := exported(t, registry)
			steps := &groupNamed(t, envelope, "recipe-details").Fields[1]
			steps.Fields = append(steps.Fields, conditioned("timing", steps.Fields[0].Key))
			raiseOn(t, pool, "core.content_fields", "UPDATE", "NEW.parent_field_id IS NOT NULL")
			return importing(envelope)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			pool, registry := definedSite(t)
			request := prepareImport(t, pool, registry)

			_, err := definitions.Apply(t.Context(), content.NewRegistry(postgres.NewTypeStore(pool)), request)

			if err == nil {
				t.Errorf("%s: Apply() error = nil, want the rejected write reported", name)
			}
		})
	}
}

func TestApplyReportsATypeItCannotReadBackOnceItWrites(t *testing.T) {
	t.Parallel()

	pool, _ := declaringPool(t)
	store := &unlistingStore{TypeStore: postgres.NewTypeStore(pool)}
	registry := content.NewRegistry(store)
	siteDefined(t, registry)
	envelope := exported(t, registry)
	relabeling(t, envelope, content.TypePost, "Entry")
	for i := range envelope.Types {
		if envelope.Types[i].Key == "recipe" {
			envelope.Types[i].Description = nil
			envelope.Types[i].PluralLabel = "Dishes"
		}
	}

	_, err := definitions.Apply(t.Context(), registry, importing(envelope))

	if !errors.Is(err, errTypesUnread) {
		t.Errorf("Apply() error = %v, want the refused read of the types reported", err)
	}
}
