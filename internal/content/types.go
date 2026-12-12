// SPDX-License-Identifier: Apache-2.0

package content

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// TypePost is the key of the built-in post type.
const TypePost = "post"

// ErrTypeNotFound reports that no content type carries the requested key.
var ErrTypeNotFound = errors.New("content: type not found")

// ErrTypeTaken reports that a content type already carries the requested key.
var ErrTypeTaken = errors.New("content: type key taken")

// ErrRouteWordTaken reports that another content type answers under the route word.
var ErrRouteWordTaken = errors.New("content: route word taken")

// ErrRouteWordReserved reports that the route word names a place the CMS keeps.
var ErrRouteWordReserved = errors.New("content: route word reserved")

// ErrRootTaken reports that another content type already lives at the root.
var ErrRootTaken = errors.New("content: another type holds the root")

// ErrDefaultRequired reports that the default content type may not be deactivated or removed.
var ErrDefaultRequired = errors.New("content: the default type must stay")

// ErrTypeInUse reports that the content type still holds content.
var ErrTypeInUse = errors.New("content: type still holds content")

// ErrNestingInUse reports that items of the content type still sit inside one another.
var ErrNestingInUse = errors.New("content: items of the type still nest")

// NestingInUse returns the refusal to stop the type nesting while the counted items sit inside others.
func NestingInUse(key string, items int) error {
	return Refuse(ErrNestingInUse, "type_nesting_in_use",
		fmt.Sprintf("%s: %d in %s", ErrNestingInUse, items, key), Details{"type": key, "items": items})
}

// ErrAddressOutsideRouteWord reports that an address of the content type does not start with its route word.
var ErrAddressOutsideRouteWord = errors.New("content: an address of the type sits outside its route word")

// AddressOutsideRouteWord returns the error naming the type, its word, how many addresses sit outside it and the first.
func AddressOutsideRouteWord(key, word string, items int, path string) error {
	return Refuse(ErrAddressOutsideRouteWord, "address_outside_route_word",
		fmt.Sprintf("%s: %s under %q, %d outside, first %q", ErrAddressOutsideRouteWord, key, word, items, path),
		Details{"type": key, "word": word, "items": items, "path": path})
}

// ErrTypeInactive reports that the content type is not active.
var ErrTypeInactive = errors.New("content: type is not active")

// ErrInvalidKey reports that a type key is not a lowercase word.
var ErrInvalidKey = errors.New("content: invalid type key")

// ErrInvalidRouteWord reports that a route word is not a lowercase word.
var ErrInvalidRouteWord = errors.New("content: invalid route word")

// ErrInvalidLabel reports that a type carries no label.
var ErrInvalidLabel = errors.New("content: invalid type label")

// ErrInvalidPageKind reports that a page kind is not one the CMS renders.
var ErrInvalidPageKind = errors.New("content: invalid page kind")

// ErrInvalidRevisionCap reports that a revision cap is not a number of rows.
var ErrInvalidRevisionCap = errors.New("content: invalid revision cap")

// PageKind is what the public page of one content item renders.
type PageKind string

// The page kinds a content type declares.
const (
	PageKindSingle  PageKind = "single"
	PageKindArchive PageKind = "archive"
)

// typeWord matches a key or route word: a lowercase letter, then lowercase
// letters, digits or hyphens.
var typeWord = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ReservedRouteWords are the first address segments the CMS keeps for itself.
var ReservedRouteWords = []string{"admin", "api", "gophenberg", "_gophenberg", "media"}

// Type describes a kind of content the CMS stores.
type Type struct {
	Key           string
	SingularLabel string
	PluralLabel   string
	Description   string
	RouteWord     string
	Hierarchical  bool
	Revisions     bool
	RevisionCap   int
	PageKind      PageKind
	Default       bool
	Active        bool
	Origin        string
	Fields        []Field
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TypeStore persists the content type registry and its field definitions.
type TypeStore interface {
	List(ctx context.Context) ([]Type, error)
	ByKey(ctx context.Context, key string) (Type, error)
	Create(ctx context.Context, t Type) (Type, error)
	Update(ctx context.Context, t Type) (Type, error)
	Delete(ctx context.Context, key string) error
	Nested(ctx context.Context, key string) (int, error)
	ListGroups(ctx context.Context) ([]Group, error)
	CreateGroup(ctx context.Context, g Group) (Group, error)
	UpdateGroup(ctx context.Context, g Group, repointed []Field, recheck Recheck) (Group, error)
	DeleteGroup(ctx context.Context, id int, recheck Recheck) error
	DeleteFieldsOfGroup(ctx context.Context, groupID int, keys []string, recheck Recheck) error
	ReorderGroups(ctx context.Context, ids []int) error
	CreateFieldInGroup(ctx context.Context, groupID int, f Field, recheck Recheck) (Field, error)
	CreateSubField(ctx context.Context, parentID int, f Field, limit int) (Field, error)
	DeleteSubField(ctx context.Context, id int, recheck Recheck) error
	UpdateSubField(ctx context.Context, id int, f Field, expectedUpdatedAt time.Time) (Field, error)
	ReorderSubFields(ctx context.Context, parentID int, keys []string) error
	UpdateFieldInGroup(
		ctx context.Context, groupID int, f Field, expectedUpdatedAt time.Time, recheck Recheck,
	) (Field, error)
	DeleteFieldInGroup(ctx context.Context, groupID int, key string, recheck Recheck) error
	ReorderFieldsInGroup(ctx context.Context, groupID int, keys []string) error
	MoveField(ctx context.Context, id, toGroup, toParent, limit int, recheck Recheck) (Field, error)
	AdoptType(ctx context.Context, key string) error
	AdoptGroup(ctx context.Context, key string) error
}

// NewType returns a content type with valid properties, or the reason it is not one.
func NewType(key, singular, plural, routeWord string) (Type, error) {
	now := time.Now().UTC()
	t := Type{
		Key:           strings.TrimSpace(key),
		SingularLabel: strings.TrimSpace(singular),
		PluralLabel:   strings.TrimSpace(plural),
		RouteWord:     strings.TrimSpace(routeWord),
		Revisions:     true,
		RevisionCap:   defaultRevisionCap,
		PageKind:      PageKindSingle,
		Active:        true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := t.Validate(); err != nil {
		return Type{}, err
	}
	return t, nil
}

// defaultRevisionCap bounds the revisions a new content type keeps.
const defaultRevisionCap = 100

// Validate reports whether the type's properties are valid.
func (t Type) Validate() error {
	if !typeWord.MatchString(t.Key) {
		return ErrInvalidKey
	}
	if t.SingularLabel == "" || t.PluralLabel == "" {
		return ErrInvalidLabel
	}
	if t.RevisionCap < 0 || t.RevisionCap > math.MaxInt32 {
		return ErrInvalidRevisionCap
	}
	if err := t.validatePageKind(); err != nil {
		return err
	}
	return t.validateRouteWord()
}

// ValidateChange reports whether the type may replace stored, or join the registry when stored is zero.
func (t Type) ValidateChange(stored Type) error {
	if err := t.Validate(); err != nil {
		return err
	}
	if t.RouteWord == PageWord && stored.RouteWord != PageWord {
		return ErrRouteWordReserved
	}
	return nil
}

// validatePageKind reports whether the CMS renders the type's item page.
func (t Type) validatePageKind() error {
	switch t.PageKind {
	case PageKindSingle, PageKindArchive:
		return nil
	default:
		return Refuse(
			ErrInvalidPageKind,
			"page_kind_unknown",
			ErrInvalidPageKind.Error(),
			Details{
				"value":   string(t.PageKind),
				"allowed": []PageKind{PageKindSingle, PageKindArchive},
			},
		)
	}
}

// validateRouteWord reports whether the route word may address the type.
func (t Type) validateRouteWord() error {
	for _, reserved := range ReservedRouteWords {
		if t.RouteWord == reserved {
			return ErrRouteWordReserved
		}
	}
	if t.RouteWord == "" {
		if t.Default {
			return nil
		}
		return Refuse(ErrRootTaken, "route_word_required", "content: a route word is required", nil)
	}
	if !typeWord.MatchString(t.RouteWord) {
		return ErrInvalidRouteWord
	}
	return nil
}

// DerivedRouteWord returns the type's plural label as a route word, else its key unless the key is [PageWord].
func (t Type) DerivedRouteWord() string {
	word := slugOf(strings.ReplaceAll(t.PluralLabel, "_", " "))
	if typeWord.MatchString(word) || t.Key == PageWord {
		return cmp.Or(word, untitledSlug)
	}
	return t.Key
}
