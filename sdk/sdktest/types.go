// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/gopherium/gophenberg/sdk"
)

var _ sdk.TypeRegistrar = (*Types)(nil)

// errGroupNotFound is the error of declaring a field for a group nobody declared.
var errGroupNotFound = errors.New("sdktest: field group not found")

// Types is a type registrar that holds each definition a plugin declares, as a site that has none yet.
type Types struct {
	sdk.HostOnly
	types      []sdk.TypeDeclaration
	groups     []sdk.GroupDeclaration
	declareErr error
}

// NewTypes returns a type registrar holding no definition.
func NewTypes() *Types {
	return &Types{}
}

// FailDeclarations makes every later declaration answer err, and a nil err lets the registrar hold them again.
func (t *Types) FailDeclarations(err error) {
	t.declareErr = err
}

// DeclaredTypes returns each declared type in the order first declared, as a new slice on every call.
func (t *Types) DeclaredTypes() []sdk.TypeDeclaration {
	return slices.Clone(t.types)
}

// DeclaredGroups returns a new copy of each declared group with its fields, in the order first declared.
func (t *Types) DeclaredGroups() []sdk.GroupDeclaration {
	groups := slices.Clone(t.groups)
	for i, group := range groups {
		groups[i] = groupWith(nil, group)
	}
	return groups
}

// DeclareType holds the type, in place of the one declared under its key before.
func (t *Types) DeclareType(_ context.Context, declaration sdk.TypeDeclaration) error {
	if t.declareErr != nil {
		return t.declareErr
	}
	i := slices.IndexFunc(t.types, func(d sdk.TypeDeclaration) bool { return d.Key == declaration.Key })
	if i < 0 {
		t.types = append(t.types, declaration)
		return nil
	}
	t.types[i] = declaration
	return nil
}

// DeclareGroup holds the group with its fields and the fields declared in it before.
func (t *Types) DeclareGroup(_ context.Context, declaration sdk.GroupDeclaration) error {
	if t.declareErr != nil {
		return t.declareErr
	}
	i := t.groupIndex(declaration.Key)
	if i < 0 {
		i = len(t.groups)
		t.groups = append(t.groups, sdk.GroupDeclaration{})
	}
	t.groups[i] = groupWith(t.groups[i].Fields, declaration)
	return nil
}

// DeclareField holds the field inside the declared group carrying groupKey, or returns an error for an unknown group.
func (t *Types) DeclareField(_ context.Context, groupKey string, declaration sdk.FieldDeclaration) error {
	if t.declareErr != nil {
		return t.declareErr
	}
	i := t.groupIndex(groupKey)
	if i < 0 {
		return fmt.Errorf("%w: %s", errGroupNotFound, groupKey)
	}
	t.groups[i].Fields = fieldsWith(t.groups[i].Fields, []sdk.FieldDeclaration{declaration})
	return nil
}

// groupIndex returns the index of the declared group carrying key, or -1 for none.
func (t *Types) groupIndex(key string) int {
	return slices.IndexFunc(t.groups, func(d sdk.GroupDeclaration) bool { return d.Key == key })
}

// groupWith returns a copy of group holding fields and its own.
func groupWith(fields []sdk.FieldDeclaration, group sdk.GroupDeclaration) sdk.GroupDeclaration {
	group.Location = cloneRules(group.Location)
	group.Fields = fieldsWith(fields, group.Fields)
	return group
}

// fieldsWith returns fields with a copy of each declaration, which keeps the inner fields its key had before.
func fieldsWith(fields, declarations []sdk.FieldDeclaration) []sdk.FieldDeclaration {
	for _, field := range declarations {
		i := slices.IndexFunc(fields, func(d sdk.FieldDeclaration) bool { return d.Key == field.Key })
		if i < 0 {
			i = len(fields)
			fields = append(fields, sdk.FieldDeclaration{})
		}
		field.Settings, field.Conditions = maps.Clone(field.Settings), cloneRules(field.Conditions)
		field.Fields = fieldsWith(fields[i].Fields, field.Fields)
		fields[i] = field
	}
	return fields
}

// cloneRules returns a copy of rules that shares no slice with them.
func cloneRules(rules [][]sdk.Rule) [][]sdk.Rule {
	clone := slices.Clone(rules)
	for i, group := range clone {
		clone[i] = slices.Clone(group)
	}
	return clone
}
