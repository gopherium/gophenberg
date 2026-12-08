// SPDX-License-Identifier: Apache-2.0

package definitions

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/gopherium/gophenberg/internal/content"
)

// ReasonRootKept names the root an import left where the site already had it.
const ReasonRootKept = "root_kept"

// ReasonNestingKept names the nesting an import left on a type whose items sit inside one another.
const ReasonNestingKept = "nesting_kept"

// Import is a definitions file with the changes the admin agreed to have taken away.
type Import struct {
	Envelope
	Confirm []DefinitionKey `json:"confirm"`
}

// DefinitionKey names one definition by its subject, key and group.
type DefinitionKey struct {
	Subject string `json:"subject"`
	Key     string `json:"key"`
	Group   string `json:"group,omitempty"`
}

// definitionKeyOf returns the key of the definition the change names.
func definitionKeyOf(change Change) DefinitionKey {
	return DefinitionKey{Subject: change.Subject, Key: change.Key, Group: change.Group}
}

// Outcome is what an import did and what it left standing.
type Outcome struct {
	Applied []Change `json:"applied"`
	Skipped []Change `json:"skipped"`
}

// run carries one import from its plan to the registry.
type run struct {
	registry            *content.Registry
	envelope            Envelope
	plan                Plan
	confirmations       map[DefinitionKey]bool
	unconfirmedArrivals map[DefinitionKey]bool
	confirmedDeletes    map[DefinitionKey]bool
	settled             content.Settled
	handing             []Change
	registered          []content.Type
	stored              []content.Group
	outcome             Outcome
}

// Apply performs what the envelope changes, taking away only what the confirmations name.
func Apply(ctx context.Context, registry *content.Registry, importRequest Import) (Outcome, error) {
	types, err := registry.All(ctx)
	if err != nil {
		return Outcome{}, err
	}
	plan, err := Compare(ctx, registry, importRequest.Envelope)
	if err != nil {
		return Outcome{}, err
	}
	confirmations := confirmationSet(importRequest.Confirm)
	importRun := &run{
		registry: registry, envelope: importRequest.Envelope, plan: plan, registered: types,
		confirmations: confirmations, unconfirmedArrivals: unconfirmedArrivalsOf(plan, confirmations),
		confirmedDeletes: confirmedDeletesOf(plan, confirmations),
		outcome:          Outcome{Applied: []Change{}, Skipped: []Change{}},
	}
	for _, stage := range []func(context.Context) error{
		importRun.refresh, importRun.settle, importRun.unconfirmedArrivalsUnread, importRun.remainingDefinitionsValid,
		importRun.applyTypes, importRun.deleteConfirmedGroups, importRun.refresh, importRun.applyGroups, importRun.refresh,
		importRun.moveFieldsAway, importRun.refresh, importRun.applyFields, importRun.refresh, importRun.applyConditions,
		importRun.removeDroppedDefinitions, importRun.refresh, importRun.orders,
	} {
		if err := stage(ctx); err != nil {
			return Outcome{}, err
		}
	}
	return importRun.outcome, nil
}

// refresh reads the stored groups the rest of the import stands on.
func (r *run) refresh(ctx context.Context) error {
	groups, err := r.registry.Groups(ctx)
	if err != nil {
		return err
	}
	r.stored = groups
	return nil
}

// groupKeyed returns the stored group carrying the key, or a zero group when the site holds none.
func (r *run) groupKeyed(key string) content.Group {
	held, _ := groupAmongStored(r.stored, key)
	return held
}

// confirmationSet returns the definition keys the admin confirmed, as a set.
func confirmationSet(definitionKeys []DefinitionKey) map[DefinitionKey]bool {
	confirmations := make(map[DefinitionKey]bool, len(definitionKeys))
	for _, definitionKey := range definitionKeys {
		confirmations[definitionKey] = true
	}
	return confirmations
}

// isConfirmed reports whether the admin confirmed taking the change away.
func (r *run) isConfirmed(c Change) bool {
	return r.confirmations[definitionKeyOf(c)]
}

// did records a change the import made.
func (r *run) did(c Change) {
	r.outcome.Applied = append(r.outcome.Applied, c)
}

// left records a change the import did not make.
func (r *run) left(c Change) {
	r.outcome.Skipped = append(r.outcome.Skipped, c)
}

// plannedFor returns the plan's changes for one definition, in plan order.
func (r *run) plannedFor(subject, group, key string) []Change {
	held := make([]Change, 0, 2)
	for _, c := range r.plan.Changes {
		if c.Subject == subject && c.Group == group && c.Key == key {
			held = append(held, c)
		}
	}
	return held
}

// warned reports whether the plan carries the warning for the type.
func (r *run) warned(code, key string) bool {
	for _, held := range r.plan.Warnings {
		if held.Code == code && held.Key == key {
			return true
		}
	}
	return false
}

// applyTypes stores the types the envelope brings and carries what it changed onto the stored ones.
func (r *run) applyTypes(ctx context.Context) error {
	for _, declaredType := range r.envelope.Types {
		changes := r.plannedFor(SubjectType, "", declaredType.Key)
		if len(changes) == 0 {
			continue
		}
		if err := r.applyType(ctx, declaredType, changes[0]); err != nil {
			return err
		}
	}
	return nil
}

// applyType stores or carries one type, stamping a write now, leaving the root and nesting where content keeps them.
func (r *run) applyType(ctx context.Context, declaredType TypeDefinition, change Change) error {
	storedType, err := r.storedType(ctx, declaredType.Key, change.Action)
	if err != nil {
		return err
	}
	contentType := described(typeFrom(declaredType), declaredType, storedType)
	now := time.Now().UTC()
	contentType.CreatedAt, contentType.UpdatedAt = now, now
	if r.warned(WarningRootMoved, declaredType.Key) {
		r.left(r.kept(change, declaredType, ReasonRootKept))
		contentType = beside(contentType, storedType, change.Action)
	}
	if r.warned(WarningNestingKept, declaredType.Key) {
		r.left(r.kept(change, declaredType, ReasonNestingKept))
		contentType.Hierarchical = true
	}
	if change.Action == ActionCreate {
		if _, err := r.registry.Create(ctx, contentType); err != nil {
			return err
		}
		r.did(change)
		return nil
	}
	if err := r.carryType(ctx, storedType, contentType, declaredType, change); err != nil {
		return err
	}
	r.did(change)
	return nil
}

// storedType returns the type the site holds under the key, or a zero type when the import creates one the site lacks.
func (r *run) storedType(ctx context.Context, key, action string) (content.Type, error) {
	stored, err := r.registry.ByKey(ctx, key)
	if action == ActionCreate && errors.Is(err, content.ErrTypeNotFound) {
		return content.Type{}, nil
	}
	return stored, err
}

// described returns the type carrying the description the file names, or the one the site holds now when it names none.
func described(wanted content.Type, declared TypeDefinition, stored content.Type) content.Type {
	if declared.Description != nil {
		wanted.Description = *declared.Description
		return wanted
	}
	wanted.Description = stored.Description
	return wanted
}

// carryType skips a type the site already holds, else stores it, leaving its nesting on when an item nested meanwhile.
func (r *run) carryType(
	ctx context.Context, stored, wanted content.Type, declared TypeDefinition, planned Change,
) error {
	err := r.carryOver(ctx, stored, wanted)
	if !errors.Is(err, content.ErrNestingInUse) {
		return err
	}
	r.left(r.kept(planned, declared, ReasonNestingKept))
	wanted.Hierarchical = true
	return r.carryOver(ctx, stored, wanted)
}

// carryOver writes the edited type over the stored one unless the two say the same thing.
func (r *run) carryOver(ctx context.Context, stored, wanted content.Type) error {
	if sameType(stored, wanted) {
		return nil
	}
	_, err := r.registry.Update(ctx, wanted)
	return err
}

// kept returns the change the import leaves undone on the type, naming why.
func (r *run) kept(planned Change, declared TypeDefinition, reason string) Change {
	return Change{
		Action: planned.Action, Subject: SubjectType, Key: declared.Key,
		Label: declared.SingularLabel, Reason: reason,
	}
}

// beside returns the type standing next to the site's own root rather than in its place.
func beside(wanted, stored content.Type, action string) content.Type {
	if action == ActionCreate {
		wanted.Default, wanted.RouteWord = false, wanted.DerivedRouteWord()
		return wanted
	}
	wanted.Default, wanted.RouteWord = stored.Default, stored.RouteWord
	return wanted
}

// applyGroups stores the groups the envelope brings and carries what it changed onto the stored ones.
func (r *run) applyGroups(ctx context.Context) error {
	for _, declaredGroup := range r.envelope.Groups {
		changes := r.plannedFor(SubjectGroup, "", declaredGroup.Key)
		if len(changes) == 0 || changes[0].Action == ActionDelete {
			continue
		}
		if changes[0].Action == ActionCreate && r.hasOnlyUnconfirmedArrivals(declaredGroup) {
			r.left(changes[0])
			continue
		}
		if err := r.applyGroup(ctx, declaredGroup, changes[0]); err != nil {
			return err
		}
	}
	return nil
}

// hasOnlyUnconfirmedArrivals reports whether the group declares fields and each arrives by a move nobody confirmed.
func (r *run) hasOnlyUnconfirmedArrivals(declaredGroup GroupDefinition) bool {
	return len(declaredGroup.Fields) > 0 && !slices.ContainsFunc(declaredGroup.Fields, func(d FieldDefinition) bool {
		return !r.unconfirmedArrivals[DefinitionKey{Subject: SubjectField, Key: d.Key, Group: declaredGroup.Key}]
	})
}

// applyGroup stores or carries one group, resting it when the file says it rests.
func (r *run) applyGroup(ctx context.Context, declaredGroup GroupDefinition, change Change) error {
	group := content.Group{
		Key: declaredGroup.Key, Title: declaredGroup.Title, Location: declaredGroup.Location, Active: declaredGroup.Active,
	}
	if change.Action == ActionCreate {
		createdGroup, err := r.registry.CreateGroup(ctx, group)
		if err != nil {
			return err
		}
		if createdGroup.Active == declaredGroup.Active {
			r.did(change)
			return nil
		}
		group.ID, group.UpdatedAt = createdGroup.ID, createdGroup.UpdatedAt
	}
	if group.ID == 0 {
		storedGroup := r.groupKeyed(declaredGroup.Key)
		group.ID, group.UpdatedAt = storedGroup.ID, storedGroup.UpdatedAt
	}
	if _, err := r.registry.UpdateGroupSettled(ctx, group, r.settledBacklinks(declaredGroup)); err != nil {
		return err
	}
	r.did(change)
	return nil
}
