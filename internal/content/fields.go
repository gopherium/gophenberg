// SPDX-License-Identifier: Apache-2.0

package content

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrFieldNotFound reports that the type declares no field under the key.
var ErrFieldNotFound = errors.New("content: field not found")

// ErrFieldTooDeep reports that a field would stand deeper than a container tree runs.
var ErrFieldTooDeep = errors.New("content: field nested too deep")

// DefaultFieldDepth is how many containers a field may stand inside when the site names no limit.
const DefaultFieldDepth = 32

// ErrFieldTaken reports that the type already declares a field under the key.
var ErrFieldTaken = errors.New("content: field key taken")

// ErrFieldOrder reports that an order does not name every declared field exactly once.
var ErrFieldOrder = errors.New("content: incomplete field order")

// ErrInvalidFieldKey reports that a field key is not a lowercase word.
var ErrInvalidFieldKey = errors.New("content: invalid field key")

// ErrInvalidFieldLabel reports that a field carries no label.
var ErrInvalidFieldLabel = errors.New("content: invalid field label")

// ErrInvalidFieldKind reports that a field kind is not one the CMS holds.
var ErrInvalidFieldKind = errors.New("content: invalid field kind")

// ErrRelationNeedsTarget reports that a relation field names no target type.
var ErrRelationNeedsTarget = errors.New("content: a relation field needs a target type")

// ErrFieldNotRelational reports a target or many on a kind that takes neither.
var ErrFieldNotRelational = errors.New("content: the kind takes no target or many")

// ErrTargetUnknown reports that a relation field targets an unregistered type.
var ErrTargetUnknown = errors.New("content: relation target unknown")

// ErrTypeTargeted reports that a relation field of another type still targets the type.
var ErrTypeTargeted = errors.New("content: a field still targets the type")

// FieldKind is the shape of value a field holds.
type FieldKind string

// The field kinds a content type declares.
const (
	FieldKindText     FieldKind = "text"
	FieldKindNumber   FieldKind = "number"
	FieldKindBoolean  FieldKind = "boolean"
	FieldKindDate     FieldKind = "date"
	FieldKindMedia    FieldKind = "media"
	FieldKindRelation FieldKind = "relation"
	FieldKindChoice   FieldKind = "choice"
	FieldKindSection  FieldKind = "section"
	FieldKindRepeater FieldKind = "repeater"
	FieldKindFlexible FieldKind = "flexible"
	FieldKindLayout   FieldKind = "layout"

	FieldKindBacklinks FieldKind = "backlinks"
	FieldKindLink      FieldKind = "link"
)

// fieldKinds are the field kinds the CMS holds, in the order an error lists them.
var fieldKinds = []FieldKind{
	FieldKindText, FieldKindNumber, FieldKindBoolean, FieldKindDate,
	FieldKindMedia, FieldKindRelation, FieldKindChoice,
	FieldKindSection, FieldKindRepeater, FieldKindFlexible, FieldKindLayout,
	FieldKindBacklinks, FieldKindLink,
}

// Field describes one typed field a group declares, flattened onto the types its group matches.
type Field struct {
	ID        int
	GroupID   int
	ParentID  int
	TypeKey   string
	Key       string
	Label     string
	Kind      FieldKind
	RelatesTo string
	Many      bool
	Required  bool
	Origin    string
	Settings  map[string]any
	Fields    []Field
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewField returns a field definition ready to store at the top of a group, or the reason it is not one.
func NewField(f Field) (Field, error) {
	if err := f.validateKind(Field.standsAlone); err != nil {
		return Field{}, err
	}
	return built(f)
}

// validateKind reports whether the field's kind fits its place, with an error naming the kinds that do if not.
func (f Field) validateKind(validatePlace func(Field) error) error {
	if err := validatePlace(f); err != nil {
		return err
	}
	allowedKinds := slices.DeleteFunc(slices.Clone(fieldKinds), func(kind FieldKind) bool {
		return validatePlace(Field{Kind: kind}) != nil
	})
	return validateAllowedValue(f.Kind, allowedKinds, ErrInvalidFieldKind, "field_kind_unknown")
}

// standsAlone reports the reason the field may not stand at the top of a group, or nothing when it may.
func (f Field) standsAlone() error {
	if f.Kind == FieldKindLayout {
		return Refuse(ErrFieldShape, "field_layout_alone",
			fmt.Sprintf("%s: a layout stands under a flexible", ErrFieldShape),
			Details{"field": f.Key})
	}
	return nil
}

// built returns the field trimmed, stamped and validated, or the reason it may not be stored.
func built(f Field) (Field, error) {
	f.TypeKey = strings.TrimSpace(f.TypeKey)
	f.Key = strings.TrimSpace(f.Key)
	f.Label = strings.TrimSpace(f.Label)
	f.RelatesTo = strings.TrimSpace(f.RelatesTo)
	now := time.Now().UTC()
	f.CreatedAt, f.UpdatedAt = now, now
	if err := f.Validate(); err != nil {
		return Field{}, err
	}
	return f, nil
}

// Validate reports whether the field definition may be stored.
func (f Field) Validate() error {
	if !typeWord.MatchString(f.Key) {
		return ErrInvalidFieldKey
	}
	if f.Label == "" {
		return ErrInvalidFieldLabel
	}
	if err := validateAllowedValue(f.Kind, fieldKinds, ErrInvalidFieldKind, "field_kind_unknown"); err != nil {
		return err
	}
	if err := f.validateRequired(); err != nil {
		return err
	}
	if err := ValidateSettings(f.Kind, f.Settings); err != nil {
		return err
	}
	if err := f.validateCounts(); err != nil {
		return err
	}
	return f.validateRelation()
}

// validateRequired reports whether the required flag stands on a kind holding a value of its own.
func (f Field) validateRequired() error {
	if !f.Required || f.Kind.filled() {
		return nil
	}
	return Refuse(ErrFieldShape, "field_never_required",
		fmt.Sprintf("%s: a %s holds no value to require", ErrFieldShape, f.Kind),
		Details{"field": f.Key, "kind": string(f.Kind)})
}

// filled reports whether the kind holds a value of its own that a person fills in.
func (k FieldKind) filled() bool {
	return k != FieldKindBacklinks && k != FieldKindLayout
}

// validateCounts reports whether the field counts items it can hold more than one of.
func (f Field) validateCounts() error {
	if f.Kind != FieldKindMedia || f.Many {
		return nil
	}
	for _, name := range []string{SettingMin, SettingMax} {
		if _, named := settingNumber(f.Settings[name]); named {
			return Refuse(ErrSettingUnknown, "setting_unknown",
				fmt.Sprintf("%s: %s on one %s", ErrSettingUnknown, name, f.Kind),
				Details{"setting": name, "kind": string(f.Kind)})
		}
	}
	return nil
}

// Holds reports whether the kind carries sub fields of its own.
func (k FieldKind) Holds() bool {
	return k.holdsOne() || k == FieldKindRepeater || k == FieldKindFlexible
}

// holdsOne reports whether the kind holds one object of sub field values rather than rows of them.
func (k FieldKind) holdsOne() bool {
	return k == FieldKindSection || k == FieldKindLayout
}

// NewSubField returns a field definition ready to store inside the parent kind, or the reason it is not one.
func NewSubField(f Field, parent FieldKind) (Field, error) {
	validatePlace := func(field Field) error { return field.standsInside(parent) }
	if err := f.validateKind(validatePlace); err != nil {
		return Field{}, err
	}
	return built(f)
}

// standsInside reports the reason the field may not stand inside the parent kind, or nothing when it may.
func (f Field) standsInside(parent FieldKind) error {
	if !parent.Holds() {
		return Refuse(ErrFieldShape, "field_parent_holds_none",
			fmt.Sprintf("%s: %s holds no sub fields", ErrFieldShape, parent),
			Details{"kind": string(parent)})
	}
	if f.Kind == FieldKindBacklinks {
		return Refuse(ErrFieldShape, "field_backlinks_inside",
			fmt.Sprintf("%s: a backlinks stands outside a container", ErrFieldShape),
			Details{"field": f.Key})
	}
	if f.Kind == FieldKindLayout && parent != FieldKindFlexible {
		return Refuse(ErrFieldShape, "field_layout_outside",
			fmt.Sprintf("%s: a layout stands under a flexible, not a %s", ErrFieldShape, parent),
			Details{"field": f.Key, "kind": string(parent)})
	}
	if parent == FieldKindFlexible && f.Kind != FieldKindLayout {
		return Refuse(ErrFieldShape, "field_flexible_takes_layouts",
			fmt.Sprintf("%s: a flexible holds layouts, not a %s", ErrFieldShape, f.Kind),
			Details{"field": f.Key, "kind": string(f.Kind)})
	}
	return nil
}

// holdsMany reports whether the kind takes many values under one key.
func holdsMany(kind FieldKind) bool {
	return kind == FieldKindRelation || kind == FieldKindMedia
}

// validateRelation reports whether the target and many match the kind.
func (f Field) validateRelation() error {
	if f.Many && !holdsMany(f.Kind) {
		return ErrFieldNotRelational
	}
	if f.Kind != FieldKindRelation {
		if f.RelatesTo != "" {
			return ErrFieldNotRelational
		}
		return nil
	}
	if f.RelatesTo == "" {
		return ErrRelationNeedsTarget
	}
	if !typeWord.MatchString(f.RelatesTo) {
		return Refuse(ErrInvalidKey, "relation_target_key_malformed",
			"content: invalid relation target key", nil)
	}
	return nil
}
