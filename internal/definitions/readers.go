// SPDX-License-Identifier: Apache-2.0

package definitions

import (
	"context"
	"strings"

	"github.com/gopherium/gophenberg/internal/content"
)

// storedReader is a stored field reading another, with the group and dotted path it stands at.
type storedReader struct {
	group string
	path  string
	field content.Field
}

// confirmedDeletesOf returns the keys of the plan's deletes the admin confirmed.
func confirmedDeletesOf(plan Plan, confirmations map[DefinitionKey]bool) map[DefinitionKey]bool {
	confirmedDeletes := make(map[DefinitionKey]bool, len(plan.Changes))
	for _, c := range plan.Changes {
		definitionKey := definitionKeyOf(c)
		if c.Action == ActionDelete && confirmations[definitionKey] {
			confirmedDeletes[definitionKey] = true
		}
	}
	return confirmedDeletes
}

// unconfirmedArrivalsOf returns the keys of the arrivals of every move the admin left unconfirmed.
func unconfirmedArrivalsOf(plan Plan, confirmations map[DefinitionKey]bool) map[DefinitionKey]bool {
	unconfirmedArrivals := map[DefinitionKey]bool{}
	for _, c := range plan.Changes {
		if !movedAway(c) || confirmations[definitionKeyOf(c)] {
			continue
		}
		for _, arrival := range arrivals(plan.Changes, c) {
			unconfirmedArrivals[definitionKeyOf(arrival)] = true
		}
	}
	return unconfirmedArrivals
}

// unconfirmedArrivalsUnread rejects, before any write, a declared field reading an arrival whose move nobody confirmed.
func (r *run) unconfirmedArrivalsUnread(context.Context) error {
	for _, d := range r.envelope.Groups {
		if err := r.unconfirmedArrivalsUnreadAtLevel(d.Key, "", d.Fields); err != nil {
			return err
		}
	}
	return nil
}

// unconfirmedArrivalsUnreadAtLevel rejects a declared field reading an unconfirmed arrival, at one level and below.
func (r *run) unconfirmedArrivalsUnreadAtLevel(group, path string, level []FieldDefinition) error {
	for _, declaredField := range level {
		key := path + declaredField.Key
		if r.unconfirmedArrivals[DefinitionKey{Subject: SubjectField, Key: key, Group: group}] {
			continue
		}
		if source, isReader := r.unconfirmedArrivalReadBy(group, path, fieldFrom(declaredField)); isReader {
			return content.ReadBy(source, declaredField.Key)
		}
		if err := r.unconfirmedArrivalsUnreadAtLevel(group, key+".", declaredField.Fields); err != nil {
			return err
		}
	}
	return nil
}

// unconfirmedArrivalReadBy returns the unconfirmed arrival a field reads by a sibling rule or as a backlinks anywhere.
func (r *run) unconfirmedArrivalReadBy(group, path string, field content.Field) (string, bool) {
	for _, change := range r.plan.Changes {
		if !r.unconfirmedArrivals[DefinitionKey{Subject: SubjectField, Key: change.Key, Group: change.Group}] {
			continue
		}
		steps := strings.Split(change.Key, ".")
		source := steps[len(steps)-1]
		if content.ReadsThrough(field, change.Group, steps) {
			return source, true
		}
		if change.Group != group || change.Key != path+source {
			continue
		}
		if _, isReferenced := content.Referenced([]content.Field{field}, source); isReferenced {
			return source, true
		}
	}
	return "", false
}

// settledBacklinks returns the group's stored backlinks the import answers for itself.
func (r *run) settledBacklinks(declaredGroup GroupDefinition) content.Settled {
	backlinkIDs := content.Settled{}
	for _, f := range r.groupKeyed(declaredGroup.Key).Fields {
		if f.Kind == content.FieldKindBacklinks && r.isBacklinksSettled(declaredGroup, f) {
			backlinkIDs[f.ID] = true
		}
	}
	return backlinkIDs
}

// isBacklinksSettled reports whether the import takes the backlinks away, points it elsewhere or replaces its relation.
func (r *run) isBacklinksSettled(declaredGroup GroupDefinition, backlinksField content.Field) bool {
	if r.isFieldDeleted(declaredGroup.Key, backlinksField.Key) {
		return true
	}
	d, isDeclared := declaredByKey(declaredGroup.Fields, backlinksField.Key)
	if !isDeclared {
		return false
	}
	source := strings.Join(content.SourceFieldOf(backlinksField), ".")
	return !sameSettings(backlinksField.Settings, d.Settings) ||
		r.isFieldDeleted(content.SourceGroupOf(backlinksField), source)
}

// settle names the stored readers the import answers for, refusing before any write a reader it leaves behind.
func (r *run) settle(context.Context) error {
	r.settled = content.Settled{}
	for _, g := range r.stored {
		if err := r.settleLevel(g, "", g.Fields); err != nil {
			return err
		}
	}
	return nil
}

// settleLevel settles the readers of every field one level of a stored group gives up, then the levels inside.
func (r *run) settleLevel(storedGroup content.Group, path string, level []content.Field) error {
	for _, f := range level {
		key := path + f.Key
		if r.isFieldDeleted(storedGroup.Key, key) {
			if err := r.settleReaders(r.readersOf(storedGroup, path, level, f), f); err != nil {
				return err
			}
		}
		if err := r.settleLevel(storedGroup, key+".", f.Fields); err != nil {
			return err
		}
	}
	return nil
}

// settleReaders records every reader the import takes away or declares anew, rejecting one it leaves as stored.
func (r *run) settleReaders(readers []storedReader, deletedField content.Field) error {
	for _, reader := range readers {
		if !r.isFieldDeleted(reader.group, reader.path) && !r.declares(reader.group, reader.path) {
			return content.ReadBy(deletedField.Key, reader.field.Key)
		}
		r.settled[reader.field.ID] = true
	}
	return nil
}

// readersOf returns the siblings whose rules read the field and the backlinks whose source runs through it.
func (r *run) readersOf(g content.Group, path string, level []content.Field, gone content.Field) []storedReader {
	held := make([]storedReader, 0, 1)
	for _, f := range level {
		if _, reads := content.Referenced([]content.Field{f}, gone.Key); reads {
			held = append(held, storedReader{group: g.Key, path: path + f.Key, field: f})
		}
	}
	through := strings.Split(path+gone.Key, ".")
	for _, other := range r.stored {
		for _, f := range other.Fields {
			if content.ReadsThrough(f, g.Key, through) {
				held = append(held, storedReader{group: other.Key, path: f.Key, field: f})
			}
		}
	}
	return held
}

// isFieldDeleted reports whether the import deletes the stored field, alone or with its group.
func (r *run) isFieldDeleted(group, path string) bool {
	return r.confirmedDeletes[DefinitionKey{Subject: SubjectGroup, Key: group}] ||
		r.confirmedDeletes[DefinitionKey{Subject: SubjectField, Key: path, Group: group}]
}

// declares reports whether the file stands a field at the dotted path inside the group.
func (r *run) declares(group, path string) bool {
	for _, d := range r.envelope.Groups {
		if d.Key == group {
			return declaredAlong(d.Fields, strings.Split(path, "."))
		}
	}
	return false
}

// declaredAlong reports whether the declared fields hold one along the key segments.
func declaredAlong(declared []FieldDefinition, path []string) bool {
	held, found := declaredByKey(declared, path[0])
	if !found || len(path) == 1 {
		return found
	}
	return declaredAlong(held.Fields, path[1:])
}
