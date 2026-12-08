// SPDX-License-Identifier: Apache-2.0

package definitions

import (
	"context"
	"errors"

	"github.com/gopherium/gophenberg/internal/content"
)

// ErrSubjectUnknown reports a definition named as something the site does not hold.
var ErrSubjectUnknown = errors.New("definitions: no definition answers to that subject")

// Held is one definition named by what it is and the key it stands under.
type Held struct {
	Subject string `json:"subject"`
	Key     string `json:"key"`
}

// Walk is what one plugin declared at a boot, what others held, what the content kept and whether the boot paused it.
type Walk struct {
	Declared []Held
	Skipped  []Held
	Kept     []Held
	Paused   bool
}

// Walked is what every plugin declared at a boot, by the plugin that declared it.
type Walked map[string]Walk

// DefinitionMismatch is one definition where what the site stores does not match what the plugins declare.
type DefinitionMismatch struct {
	Subject string `json:"subject"`
	Key     string `json:"key"`
	Origin  string `json:"origin"`
	Label   string `json:"label"`
}

// Mismatches lists what no plugin declares any more, what a plugin cannot claim, and what the site's content keeps.
type Mismatches struct {
	Orphans     []DefinitionMismatch `json:"orphans"`
	Collisions  []DefinitionMismatch `json:"collisions"`
	NestingKept []DefinitionMismatch `json:"nesting_kept"`
}

// MismatchesOf returns the stored definitions that do not match what the plugins declared at the last boot.
func MismatchesOf(ctx context.Context, registry *content.Registry, declarationsByPlugin Walked) (Mismatches, error) {
	groups, err := registry.Groups(ctx)
	if err != nil {
		return Mismatches{}, err
	}
	types, err := registry.All(ctx)
	if err != nil {
		return Mismatches{}, err
	}
	return Mismatches{
		Orphans:     orphansFrom(declarationsByPlugin, types, groups),
		Collisions:  collisionsFrom(declarationsByPlugin, types, groups),
		NestingKept: nestingKeptFrom(declarationsByPlugin, types, groups),
	}, nil
}

// orphansFrom returns the stored types and groups whose plugin no longer declares them, a paused plugin aside.
func orphansFrom(declarationsByPlugin Walked, types []content.Type, groups []content.Group) []DefinitionMismatch {
	storedDefinitions := make([]DefinitionMismatch, 0, len(types)+len(groups))
	for _, storedType := range types {
		storedDefinitions = append(storedDefinitions, DefinitionMismatch{
			Subject: SubjectType, Key: storedType.Key, Origin: storedType.Origin, Label: storedType.SingularLabel,
		})
	}
	for _, storedGroup := range groups {
		storedDefinitions = append(storedDefinitions, DefinitionMismatch{
			Subject: SubjectGroup, Key: storedGroup.Key, Origin: storedGroup.Origin, Label: storedGroup.Title,
		})
	}
	orphans := []DefinitionMismatch{}
	for _, definition := range storedDefinitions {
		if orphaned(declarationsByPlugin, definition.Subject, definition.Key, definition.Origin) {
			orphans = append(orphans, definition)
		}
	}
	return orphans
}

// Adopt takes the definition the naming points at over as the site's own.
func Adopt(ctx context.Context, registry *content.Registry, held Held) error {
	switch held.Subject {
	case SubjectType:
		return registry.AdoptType(ctx, held.Key)
	case SubjectGroup:
		return registry.AdoptGroup(ctx, held.Key)
	default:
		return content.Refuse(ErrSubjectUnknown, "definition_subject_unknown",
			ErrSubjectUnknown.Error(), content.Details{"subject": held.Subject})
	}
}

// orphaned reports whether a stored row belongs to a plugin that no longer declares it, a paused plugin aside.
func orphaned(walked Walked, subject, key, origin string) bool {
	if origin == "" || walked[origin].Paused {
		return false
	}
	for _, one := range walked[origin].Declared {
		if one.Subject == subject && one.Key == key {
			return false
		}
	}
	return true
}

// collisionsFrom returns the site's own definitions a plugin declares and cannot have.
func collisionsFrom(declarationsByPlugin Walked, types []content.Type, groups []content.Group) []DefinitionMismatch {
	collisions := []DefinitionMismatch{}
	for pluginID, declarations := range declarationsByPlugin {
		collisions = append(collisions, pluginMismatches(pluginID, declarations.Skipped, types, groups)...)
	}
	return collisions
}

// nestingKeptFrom returns the types a plugin declared flat that the site's nested items keep nesting.
func nestingKeptFrom(declarationsByPlugin Walked, types []content.Type, groups []content.Group) []DefinitionMismatch {
	nestingTypes := []DefinitionMismatch{}
	for pluginID, declarations := range declarationsByPlugin {
		nestingTypes = append(nestingTypes, pluginMismatches(pluginID, declarations.Kept, types, groups)...)
	}
	return nestingTypes
}

// pluginMismatches returns the plugin's definitions, each with the plugin and the name the site lists it under.
func pluginMismatches(
	pluginID string, pluginDefinitions []Held, types []content.Type, groups []content.Group,
) []DefinitionMismatch {
	mismatches := make([]DefinitionMismatch, 0, len(pluginDefinitions))
	for _, definition := range pluginDefinitions {
		mismatches = append(mismatches, DefinitionMismatch{
			Subject: definition.Subject, Key: definition.Key, Origin: pluginID,
			Label: labelOf(definition, types, groups),
		})
	}
	return mismatches
}

// labelOf returns the name the site lists the definition the plugin could not claim under.
func labelOf(one Held, types []content.Type, groups []content.Group) string {
	if one.Subject == SubjectType {
		held, _ := typeAmong(types, one.Key)
		return held.SingularLabel
	}
	held, _ := groupAmongStored(groups, one.Key)
	return held.Title
}
