// SPDX-License-Identifier: Apache-2.0

package content

import (
	"errors"
	"fmt"
	"slices"
)

// Details holds the parts of an error a client reads as data rather than as prose.
type Details map[string]any

// Error is a sentinel carrying its condition code and the dynamic parts of the message.
type Error struct {
	Err     error
	Code    string
	Message string
	Held    Details
}

// Error returns the message the error reads as.
func (e *Error) Error() string {
	return e.Message
}

// Unwrap returns the sentinel the error stands for.
func (e *Error) Unwrap() error {
	return e.Err
}

// Refuse returns the sentinel carrying its condition code, its message and the details a client reads.
func Refuse(err error, code, message string, held Details) error {
	return &Error{Err: err, Code: code, Message: message, Held: held}
}

// validateAllowedValue reports whether value is one of allowedValues, with an error naming both under code if not.
func validateAllowedValue[T ~string](value T, allowedValues []T, sentinel error, code string) error {
	if slices.Contains(allowedValues, value) {
		return nil
	}
	return Refuse(sentinel, code, sentinel.Error(),
		Details{"value": string(value), "allowed": slices.Clone(allowedValues)})
}

// DerivedRouteWordTaken returns the error naming the type and the derived route word another type holds.
func DerivedRouteWordTaken(t Type) error {
	return Refuse(ErrRouteWordTaken, "derived_route_word_taken",
		fmt.Sprintf("%s: %q would answer under %q", ErrRouteWordTaken, t.PluralLabel, t.RouteWord),
		Details{"type": t.Key, "name": t.PluralLabel, "word": t.RouteWord})
}

// StatedRouteWordTaken returns the error naming the type and the route word it states another type holds.
func StatedRouteWordTaken(t Type) error {
	return Refuse(ErrRouteWordTaken, "stated_route_word_taken",
		fmt.Sprintf("%s: %q would answer under %q", ErrRouteWordTaken, t.PluralLabel, t.RouteWord),
		Details{"type": t.Key, "name": t.PluralLabel, "word": t.RouteWord})
}

// DerivedRouteWordReserved returns the error naming the type and the derived route word the CMS keeps.
func DerivedRouteWordReserved(t Type) error {
	return Refuse(ErrRouteWordReserved, "derived_route_word_reserved",
		fmt.Sprintf("%s: %q would answer under %q", ErrRouteWordReserved, t.PluralLabel, t.RouteWord),
		Details{"type": t.Key, "name": t.PluralLabel, "word": t.RouteWord})
}

// DerivedRouteWordMalformed returns the error naming the type and its malformed derived route word.
func DerivedRouteWordMalformed(t Type) error {
	return Refuse(ErrInvalidRouteWord, "derived_route_word_malformed",
		fmt.Sprintf("%s: %q would answer under %q", ErrInvalidRouteWord, t.PluralLabel, t.RouteWord),
		Details{"type": t.Key, "name": t.PluralLabel, "word": t.RouteWord})
}

// DerivedRouteWordError names the type and its derived route word when that word caused the failure.
func DerivedRouteWordError(t Type, err error) error {
	switch {
	case errors.Is(err, ErrRouteWordReserved):
		return DerivedRouteWordReserved(t)
	case errors.Is(err, ErrRouteWordTaken):
		return DerivedRouteWordTaken(t)
	case errors.Is(err, ErrInvalidRouteWord):
		return DerivedRouteWordMalformed(t)
	default:
		return err
	}
}

// CodeOf returns the condition code an error names, reporting false when it names none.
func CodeOf(err error) (string, bool) {
	var named *Error
	if !errors.As(err, &named) {
		return "", false
	}
	return named.Code, true
}

// DetailsOf returns the details an error carries, reporting false when it carries none.
func DetailsOf(err error) (Details, bool) {
	var named *Error
	if !errors.As(err, &named) {
		return nil, false
	}
	return named.Held, true
}
