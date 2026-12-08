// SPDX-License-Identifier: Apache-2.0

package definitions_test

import (
	"errors"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/postgres"
)

// heldAmong reports whether the list names the subject and key.
func heldAmong(list []definitions.Held, subject, key string) bool {
	for _, one := range list {
		if one.Subject == subject && one.Key == key {
			return true
		}
	}
	return false
}

// hasDefinition reports whether the mismatches name a definition of the subject and key.
func hasDefinition(mismatches []definitions.DefinitionMismatch, subject, key string) bool {
	for _, definition := range mismatches {
		if definition.Subject == subject && definition.Key == key {
			return true
		}
	}
	return false
}

func TestRegistrarNamesWhatItDeclaredAndHolds(t *testing.T) {
	t.Parallel()

	_, registrar := declaringPool(t)
	declared(t, registrar)

	held := registrar.Declared()

	if !heldAmong(held, "type", "event") || !heldAmong(held, "group", "event-details") {
		t.Errorf("Declared() = %+v, want the type and the group the plugin holds", held)
	}
	if len(registrar.Skipped()) != 0 {
		t.Errorf("Skipped() = %+v, want nothing skipped", registrar.Skipped())
	}
}

func TestRegistrarNamesWhatAnotherOwnerAlreadyHeld(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))
	site, err := content.NewType("event", "Meetup", "Meetups", "meetups")
	if err != nil {
		t.Fatalf("NewType() error = %v, want nil", err)
	}
	if _, err := registry.Create(t.Context(), site); err != nil {
		t.Fatalf("Create() error = %v, want nil", err)
	}

	if err := registrar.DeclareType(t.Context(), eventType()); err != nil {
		t.Fatalf("DeclareType() error = %v, want nil", err)
	}

	if !heldAmong(registrar.Skipped(), "type", "event") {
		t.Errorf("Skipped() = %+v, want the key the site already held", registrar.Skipped())
	}
	if heldAmong(registrar.Declared(), "type", "event") {
		t.Errorf("Declared() = %+v, want the skipped key left out", registrar.Declared())
	}
}

func TestMismatchesOfNamesNothingWhenEveryPluginRowIsStillDeclared(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	declared(t, registrar)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{
		"events": {Declared: registrar.Declared()},
	})

	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if len(mismatches.Orphans) != 0 || len(mismatches.Collisions) != 0 {
		t.Errorf("mismatches = %+v, want none", mismatches)
	}
}

func TestMismatchesOfNamesTheRowsNoPluginDeclaresAnyMore(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	declared(t, registrar)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{})

	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if !hasDefinition(mismatches.Orphans, "type", "event") {
		t.Errorf("orphans = %+v, want the type the plugin no longer declares", mismatches.Orphans)
	}
	if !hasDefinition(mismatches.Orphans, "group", "event-details") {
		t.Errorf("orphans = %+v, want the group the plugin no longer declares", mismatches.Orphans)
	}
	for _, orphan := range mismatches.Orphans {
		if orphan.Origin != "events" {
			t.Errorf("orphan = %+v, want the plugin it belonged to named", orphan)
		}
	}
}

func TestMismatchesOfNamesNoOrphanOfAPausedPlugin(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	declared(t, registrar)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{"events": {Paused: true}})

	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if len(mismatches.Orphans) != 0 {
		t.Errorf("orphans = %+v, want none of a plugin the start paused", mismatches.Orphans)
	}
}

func TestMismatchesOfNamesTheKeysAPluginCouldNotClaim(t *testing.T) {
	t.Parallel()

	pool, _ := declaringPool(t)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))
	siteType, err := content.NewType("event", "Meetup", "Meetups", "meetups")
	if err != nil {
		t.Fatalf("NewType() error = %v, want nil", err)
	}
	if _, err := registry.Create(t.Context(), siteType); err != nil {
		t.Fatalf("Create() error = %v, want nil", err)
	}

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{
		"events": {Skipped: []definitions.Held{{Subject: "type", Key: "event"}}},
	})

	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if !hasDefinition(mismatches.Collisions, "type", "event") {
		t.Fatalf("collisions = %+v, want the key the plugin could not claim", mismatches.Collisions)
	}
	if mismatches.Collisions[0].Origin != "events" || mismatches.Collisions[0].Label != "Meetup" {
		t.Errorf("collision = %+v, want the rival plugin and the site's own label named", mismatches.Collisions[0])
	}
}

func TestMismatchesOfNamesTheGroupKeyAPluginCouldNotClaim(t *testing.T) {
	t.Parallel()

	pool, _ := declaringPool(t)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))
	if _, err := registry.CreateGroup(t.Context(), content.Group{Key: "extras", Title: "Extras"}); err != nil {
		t.Fatalf("CreateGroup() error = %v, want nil", err)
	}

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{
		"events": {Skipped: []definitions.Held{{Subject: "group", Key: "extras"}}},
	})

	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if len(mismatches.Collisions) != 1 || mismatches.Collisions[0].Label != "Extras" {
		t.Errorf("collisions = %+v, want the site's own group named", mismatches.Collisions)
	}
}

func TestMismatchesOfNamesTheTypeAPluginCouldNotFlatten(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	hierarchicalType := eventType()
	hierarchicalType.Hierarchical = true
	if err := registrar.DeclareType(t.Context(), hierarchicalType); err != nil {
		t.Fatalf("DeclareType() error = %v, want nil", err)
	}
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{
		"events": {
			Declared: []definitions.Held{{Subject: "type", Key: "event"}},
			Kept:     []definitions.Held{{Subject: "type", Key: "event"}},
		},
	})

	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if !hasDefinition(mismatches.NestingKept, "type", "event") {
		t.Fatalf("nesting kept = %+v, want the type the plugin could not flatten", mismatches.NestingKept)
	}
	if mismatches.NestingKept[0].Origin != "events" || mismatches.NestingKept[0].Label != "Event" {
		t.Errorf("nesting kept = %+v, want the plugin and the stored label named", mismatches.NestingKept[0])
	}
}

func TestAdoptTakesEitherKindOfDefinitionOver(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	declared(t, registrar)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	if err := definitions.Adopt(t.Context(), registry,
		definitions.Held{Subject: "type", Key: "event"}); err != nil {
		t.Fatalf("Adopt(type) error = %v, want nil", err)
	}
	if err := definitions.Adopt(t.Context(), registry,
		definitions.Held{Subject: "group", Key: "event-details"}); err != nil {
		t.Fatalf("Adopt(group) error = %v, want nil", err)
	}

	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{})
	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if len(mismatches.Orphans) != 0 {
		t.Errorf("orphans = %+v, want the site owning what it took over", mismatches.Orphans)
	}
}

func TestDeclareTypeReportsAStoreThatWillNotHoldTheType(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	raiseOn(t, pool, "core.content_types", "INSERT", "true")

	if err := registrar.DeclareType(t.Context(), eventType()); err == nil {
		t.Errorf("DeclareType() error = nil, want the refused write reported")
	}
}

func TestAdoptRejectsASubjectNoDefinitionAnswersTo(t *testing.T) {
	t.Parallel()

	pool, registrar := declaringPool(t)
	declared(t, registrar)
	registry := content.NewRegistry(postgres.NewTypeStore(pool))

	err := definitions.Adopt(t.Context(), registry,
		definitions.Held{Subject: "banana", Key: "event-details"})

	if !errors.Is(err, definitions.ErrSubjectUnknown) {
		t.Fatalf("Adopt(banana) error = %v, want %v", err, definitions.ErrSubjectUnknown)
	}
	mismatches, err := definitions.MismatchesOf(t.Context(), registry, definitions.Walked{})
	if err != nil {
		t.Fatalf("MismatchesOf() error = %v, want nil", err)
	}
	if !hasDefinition(mismatches.Orphans, "group", "event-details") {
		t.Errorf("orphans = %+v, want the group left where it was", mismatches.Orphans)
	}
}

func TestMismatchesOfReportsARegistryItCannotRead(t *testing.T) {
	t.Parallel()

	for name, statement := range map[string]string{
		"groups behind an unreadable table": "ALTER TABLE core.field_groups RENAME COLUMN title TO retired",
		"types behind an unreadable table":  "ALTER TABLE core.content_types RENAME COLUMN singular_label TO retired",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			pool, _ := declaringPool(t)
			sabotage(t, pool, statement)

			_, err := definitions.MismatchesOf(t.Context(), content.NewRegistry(postgres.NewTypeStore(pool)),
				definitions.Walked{})

			if err == nil {
				t.Errorf("%s: error = nil, want the unreadable store reported", name)
			}
		})
	}
}
