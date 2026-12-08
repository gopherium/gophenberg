// SPDX-License-Identifier: Apache-2.0

package definitions

import (
	"context"

	"github.com/gopherium/gophenberg/internal/content"
)

// remainingDefinitionsValid rejects a file whose leftovers point at a type it takes away, read no relation or collide.
func (r *run) remainingDefinitionsValid(ctx context.Context) error {
	types, groups := r.typesAfter(), r.groupsAfter()
	for _, c := range r.plan.Changes {
		if c.Subject != SubjectType || c.Action != ActionDelete || !r.isConfirmed(c) {
			continue
		}
		if err := content.Untargeted(groups, c.Key); err != nil {
			return err
		}
	}
	if err := sourcesRead(types, groups, r.registry.Params(ctx)); err != nil {
		return err
	}
	return collisionFree(types, groups, r.registry.Params(ctx))
}

// typesAfter returns the types the import leaves standing, the ones the admin gave up left out.
func (r *run) typesAfter() []content.Type {
	types := make([]content.Type, 0, len(r.registered)+len(r.envelope.Types))
	for _, t := range typesJoined(r.envelope.Types, r.registered) {
		if !r.confirmedDeletes[DefinitionKey{Subject: SubjectType, Key: t.Key}] {
			types = append(types, t)
		}
	}
	return types
}

// groupsAfter returns the groups the import leaves standing, in its order, each holding the fields it leaves inside.
func (r *run) groupsAfter() []content.Group {
	groups := make([]content.Group, 0, len(r.stored)+len(r.envelope.Groups))
	for _, d := range r.envelope.Groups {
		storedGroup, _ := groupAmongStored(r.stored, d.Key)
		groups = append(groups, r.groupAfter(d, storedGroup))
	}
	for _, g := range r.stored {
		if !groupDeclared(r.envelope.Groups, g.Key) && !r.confirmedDeletes[DefinitionKey{Subject: SubjectGroup, Key: g.Key}] {
			groups = append(groups, g)
		}
	}
	for i := range groups {
		groups[i].ID = i + 1
	}
	return groups
}

// groupAfter returns the declared group as the import leaves it over what the site stores under its key.
func (r *run) groupAfter(declaredGroup GroupDefinition, storedGroup content.Group) content.Group {
	return content.Group{
		Key: declaredGroup.Key, Title: declaredGroup.Title, Location: declaredGroup.Location.Normalize(),
		Active: declaredGroup.Active, Origin: storedGroup.Origin,
		Fields: r.fieldsAfter(declaredGroup.Key, "", declaredGroup.Fields, storedGroup.Fields),
	}
}

// fieldsAfter returns the fields one level keeps once the import ran, the declared ones first.
func (r *run) fieldsAfter(
	group, path string, declaredFields []FieldDefinition, storedFields []content.Field,
) []content.Field {
	fields := make([]content.Field, 0, len(declaredFields)+len(storedFields))
	for _, d := range declaredFields {
		if f, isKept := r.fieldAfter(group, path, d, storedFields); isKept {
			fields = append(fields, f)
		}
	}
	for _, f := range storedFields {
		if !fieldDeclared(declaredFields, f.Key) && !r.isFieldDeleted(group, path+f.Key) {
			fields = append(fields, f)
		}
	}
	return fields
}

// fieldAfter returns the declared field as the import leaves it, or reports that it arrives by a move nobody confirmed.
func (r *run) fieldAfter(
	group, path string, declaredField FieldDefinition, storedFields []content.Field,
) (content.Field, bool) {
	key := path + declaredField.Key
	if r.unconfirmedArrivals[DefinitionKey{Subject: SubjectField, Key: key, Group: group}] {
		return content.Field{}, false
	}
	storedField, isStored := fieldByKey(storedFields, declaredField.Key)
	if isStored && replacedFor(declaredField, storedField) != "" {
		if !r.isFieldDeleted(group, key) {
			return storedField, true
		}
		storedField = content.Field{}
	}
	f := fieldFrom(declaredField)
	f.Fields = r.fieldsAfter(group, key+".", declaredField.Fields, storedField.Fields)
	return f, true
}
