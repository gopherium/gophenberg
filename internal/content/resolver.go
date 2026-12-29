// SPDX-License-Identifier: Apache-2.0

package content

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PageWord is the segment a numbered listing hides behind.
const PageWord = "page"

// Kind names what an address holds.
type Kind string

// The kinds of thing a public address answers with.
const (
	KindItem    Kind = "item"
	KindArchive Kind = "archive"
	KindTerm    Kind = "term"
)

// Address is what a public address holds.
type Address struct {
	Kind Kind
	Type Type
	Item Content
	Page int
}

// PagedItemError is the [ErrNotFound] of a page number asked of a post or page, naming the item.
type PagedItemError struct {
	Item Content
}

// Error returns the message of the miss it stands for.
func (e *PagedItemError) Error() string {
	return ErrNotFound.Error()
}

// Unwrap returns [ErrNotFound].
func (e *PagedItemError) Unwrap() error {
	return ErrNotFound
}

// AddressReader reads the published content an address holds.
type AddressReader interface {
	PublishedByPath(ctx context.Context, path string) (Content, error)
}

// TypeReader answers which type answers under a route word and which carries a key.
type TypeReader interface {
	ByRouteWord(ctx context.Context, word string) (Type, error)
	ByKey(ctx context.Context, key string) (Type, error)
}

// Resolver answers what a public address holds.
type Resolver struct {
	content AddressReader
	types   TypeReader
}

// NewResolver returns a [Resolver] reading content through store and types through registry.
func NewResolver(store AddressReader, registry TypeReader) *Resolver {
	return &Resolver{content: store, types: registry}
}

// Resolve returns what the address holds, or [ErrNotFound].
func (r *Resolver) Resolve(ctx context.Context, raw string) (Address, error) {
	if !storableAddress(raw) {
		return Address{}, ErrNotFound
	}
	address := tidy(raw)
	if RootPagination(address) {
		return r.archiveAt(ctx, address)
	}
	item, err := r.content.PublishedByPath(ctx, address)
	if err == nil {
		return r.itemAt(ctx, item, 1)
	}
	if !errors.Is(err, ErrNotFound) {
		return Address{}, err
	}
	return r.archiveAt(ctx, address)
}

// itemAt returns what an item answers with, which is a term page when its type lists its pointers.
func (r *Resolver) itemAt(ctx context.Context, item Content, page int) (Address, error) {
	listed, err := r.types.ByKey(ctx, item.Type)
	if errors.Is(err, ErrTypeNotFound) {
		return Address{}, ErrNotFound
	}
	if err != nil {
		return Address{}, err
	}
	if !listed.Active {
		return Address{}, ErrNotFound
	}
	if listed.PageKind == PageKindArchive {
		return Address{Kind: KindTerm, Type: listed, Item: item, Page: page}, nil
	}
	return Address{Kind: KindItem, Type: listed, Item: item}, nil
}

// tidy returns the address a request carries without its surrounding slashes.
func tidy(raw string) string {
	return strings.Trim(path.Clean("/"+raw), "/")
}

// storableAddress reports whether an address can name stored content.
func storableAddress(address string) bool {
	return !strings.ContainsRune(address, '\x00') && utf8.ValidString(address)
}

// archiveAt returns the listing the address names, or [ErrNotFound].
func (r *Resolver) archiveAt(ctx context.Context, address string) (Address, error) {
	word, page, err := listingAt(address)
	if err != nil {
		return Address{}, err
	}
	listed, err := r.types.ByRouteWord(ctx, word)
	if err == nil {
		return Address{Kind: KindArchive, Type: listed, Page: page}, nil
	}
	if !errors.Is(err, ErrTypeNotFound) {
		return Address{}, err
	}
	if word == address {
		return Address{}, ErrNotFound
	}
	return r.pagedItemAt(ctx, word, page)
}

// pagedItemAt returns the term page an address asks for behind the page word, or a [PagedItemError] for a post or page.
func (r *Resolver) pagedItemAt(ctx context.Context, address string, page int) (Address, error) {
	item, err := r.content.PublishedByPath(ctx, address)
	if errors.Is(err, ErrNotFound) {
		return Address{}, ErrNotFound
	}
	if err != nil {
		return Address{}, err
	}
	held, err := r.itemAt(ctx, item, page)
	if err != nil {
		return Address{}, err
	}
	if held.Kind == KindTerm {
		return held, nil
	}
	return Address{}, &PagedItemError{Item: item}
}

// listingAt returns the route word an address lists and the page it asks for.
func listingAt(address string) (string, int, error) {
	root, raw, numbered := cutPageNumber(address)
	if !numbered {
		return address, 1, nil
	}
	if strings.Trim(raw, "0123456789") != "" {
		return "", 0, ErrNotFound
	}
	page, err := strconv.Atoi(raw)
	if err != nil || page < 1 {
		return "", 0, ErrNotFound
	}
	return root, page, nil
}

// RootPagination reports whether the address names a positive page of the root listing.
func RootPagination(address string) bool {
	word, _, err := listingAt(address)
	return address != "" && err == nil && word == ""
}

// IsCanonicalForm reports whether an address has no extra slash, dot segment, page 1 or padded page number.
func IsCanonicalForm(raw string) bool {
	address := tidy(raw)
	if raw != "/"+address {
		return false
	}
	_, number, isNumbered := cutPageNumber(address)
	_, page, err := listingAt(address)
	return !isNumbered || err != nil || page > 1 && number == strconv.Itoa(page)
}

// cutPageNumber returns the address without its trailing page number, the number, and whether it carried one.
func cutPageNumber(address string) (string, string, bool) {
	root, raw, found := lastSegment(address)
	if !found {
		return address, "", false
	}
	root, word, found := lastSegment(root)
	if !found || word != PageWord {
		return address, "", false
	}
	return root, raw, true
}

// lastSegment returns an address without its last segment, that segment, and whether one was there.
func lastSegment(address string) (string, string, bool) {
	index := strings.LastIndex(address, "/")
	if index < 0 {
		if address == "" {
			return "", "", false
		}
		return "", address, true
	}
	return address[:index], address[index+1:], true
}
