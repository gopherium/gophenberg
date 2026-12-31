// SPDX-License-Identifier: Apache-2.0

// Package content defines the content object at the center of the CMS.
package content

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// ErrInvalidType reports that a content type is not registered.
var ErrInvalidType = errors.New("content: invalid type")

// UnknownType returns the error naming a content type the site does not hold.
func UnknownType(key string) error {
	return Refuse(ErrInvalidType, "type_unknown", fmt.Sprintf("%s: %s", ErrInvalidType, key), Details{"value": key})
}

// ErrInvalidAuthor reports that a content item carries no author.
var ErrInvalidAuthor = errors.New("content: invalid author")

// ErrNotFound reports that no content item exists for the requested ID.
var ErrNotFound = errors.New("content: not found")

// ErrSlugTaken reports that a content type already holds the requested slug.
var ErrSlugTaken = errors.New("content: slug taken")

// slugMaxLength bounds a generated slug in characters.
const slugMaxLength = 200

// untitledSlug is the slug of an auto-draft and of a content item whose title yields no slug characters.
const untitledSlug = "untitled"

// untitledSlugPattern matches [untitledSlug] beside the numbers, the id and the trash marks a store adds to it.
var untitledSlugPattern = regexp.MustCompile(
	`^` + untitledSlug + `(-[0-9]+)*(-[0-9a-f]{32})?(-trashed-[a-z0-9]{8})*$`,
)

// Content is a content item holding Gutenberg-serialized block HTML.
type Content struct {
	ID          uuid.UUID
	Type        string
	ParentID    *uuid.UUID
	Path        string
	Slug        string
	Title       string
	Content     string
	Excerpt     string
	Status      Status
	AuthorID    uuid.UUID
	Fields      Values
	PublishedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ListedItem is a content item as a listing carries it, beside its author's name and its parent's title.
type ListedItem struct {
	Content
	AuthorName string
	// ParentTitle is the title of the item's parent, empty at the top level or under an untitled parent.
	ParentTitle string
}

// New returns a draft [Content] of the given type under parent, slugged after its title.
func New(t Type, parent *Content, title string, authorID uuid.UUID) (Content, error) {
	if t.Key == "" {
		return Content{}, ErrInvalidType
	}
	if !t.Active {
		return Content{}, ErrTypeInactive
	}
	if authorID == uuid.Nil {
		return Content{}, ErrInvalidAuthor
	}
	slug := Slugify(title)
	path, parentID, err := placeUnder(t, parent, slug, 0)
	if err != nil {
		return Content{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Content{}, fmt.Errorf("content: generate id: %w", err)
	}
	now := time.Now().UTC()
	return Content{
		ID:        id,
		Type:      t.Key,
		ParentID:  parentID,
		Path:      path,
		Slug:      slug,
		Title:     title,
		Status:    StatusDraft,
		AuthorID:  authorID,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// NewAutoDraft returns an auto-draft [Content] of the given type at its top level, slugged [untitledSlug].
func NewAutoDraft(t Type, title string, authorID uuid.UUID) (Content, error) {
	c, err := New(t, nil, "", authorID)
	if err != nil {
		return Content{}, err
	}
	c.Title, c.Status = title, StatusAutoDraft
	return c, nil
}

// Slugify returns title as a URL slug, or [untitledSlug] when it holds no
// slug characters.
func Slugify(title string) string {
	return cmp.Or(SlugOf(title), untitledSlug)
}

// SlugOf returns title as a URL slug, empty when it holds no slug characters.
func SlugOf(title string) string {
	var b strings.Builder
	separated, afterKept := false, false
	for _, r := range FoldAccents(strings.ReplaceAll(title, "×", "x")) {
		switch slugRuneKindOf(r, afterKept) {
		case slugRuneWord:
			if separated && b.Len() > 0 {
				b.WriteRune('-')
			}
			separated, afterKept = false, true
			b.WriteRune(r)
		case slugRuneMark:
			b.WriteRune(r)
		case slugRuneSeparator:
			separated, afterKept = true, false
		case slugRuneDrop:
			afterKept = false
		}
	}
	return truncateSlug(norm.NFC.String(b.String()))
}

// slugRuneKind is the role of one title character in a slug: skipped, a word, a kept mark, a separator or dropped.
type slugRuneKind int

const (
	slugRuneSkip slugRuneKind = iota
	slugRuneWord
	slugRuneMark
	slugRuneSeparator
	slugRuneDrop
)

// strippedSymbols holds the characters beyond ASCII that a slug drops without splitting a word.
var strippedSymbols = map[rune]bool{
	0x00A1: true, 0x00A9: true, 0x00AB: true, 0x00AD: true, 0x00AE: true, 0x00B0: true, 0x00B4: true,
	0x00BB: true, 0x00BF: true, 0x02CA: true, 0x200B: true, 0x200C: true, 0x200D: true, 0x200E: true,
	0x200F: true, 0x2018: true, 0x201A: true, 0x201B: true, 0x201C: true, 0x201D: true, 0x201E: true,
	0x201F: true, 0x2022: true, 0x2026: true, 0x202A: true, 0x202B: true, 0x202C: true, 0x202D: true,
	0x202E: true, 0x2039: true, 0x203A: true, 0x2122: true, 0xFEFF: true, 0xFFFC: true,
}

// slugRuneKindOf returns the [slugRuneKind] of r, given whether the previous character was kept.
func slugRuneKindOf(r rune, afterKept bool) slugRuneKind {
	switch {
	case isApostrophe(r) || isSeparateAccent(r):
		return slugRuneSkip
	case strippedSymbols[r]:
		return slugRuneDrop
	case isSlugWord(r):
		return slugRuneWord
	case afterKept && unicode.Is(unicode.M, r):
		return slugRuneMark
	case isStrippedASCII(r):
		return slugRuneDrop
	default:
		return slugRuneSeparator
	}
}

// isSlugWord reports whether r is kept as part of a word in a slug: a letter, a digit or an underscore.
func isSlugWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// isStrippedASCII reports whether r is an ASCII character a slug drops without splitting a word.
func isStrippedASCII(r rune) bool {
	return r < utf8.RuneSelf && !unicode.IsSpace(r) && !strings.ContainsRune("./-", r)
}

// isSeparateAccent reports whether r is a combining grave, acute, macron or caron, or the grapheme joiner.
func isSeparateAccent(r rune) bool {
	switch r {
	case 0x0300, 0x0301, 0x0304, 0x030C, 0x034F:
		return true
	}
	return false
}

// truncateSlug returns slug within [slugMaxLength] characters, with no trailing hyphen and no mark cut from its letter.
func truncateSlug(slug string) string {
	runes := []rune(slug)
	if len(runes) > slugMaxLength {
		end := slugMaxLength
		for unicode.Is(unicode.M, runes[end]) {
			end--
		}
		runes = runes[:end]
	}
	return strings.TrimRight(string(runes), "-")
}
