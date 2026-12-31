// SPDX-License-Identifier: Apache-2.0

package content_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
)

func TestErrorKeepsTheSentinelFindable(t *testing.T) {
	t.Parallel()

	refused := content.Refuse(content.ErrUnknownField, "field_unknown",
		"content: unknown field: color", content.Details{"field": "color"})

	if !errors.Is(refused, content.ErrUnknownField) {
		t.Errorf("errors.Is() = false, want the sentinel still findable through the carrier")
	}
}

func TestErrorReadsAsTheProseItReplaces(t *testing.T) {
	t.Parallel()

	refused := content.Refuse(content.ErrUnknownField, "field_unknown",
		"content: unknown field: color", content.Details{"field": "color"})

	if got := refused.Error(); got != "content: unknown field: color" {
		t.Errorf("Error() = %q, want the message a log and a catalogless client already read", got)
	}
}

func TestErrorCarriesItsDetails(t *testing.T) {
	t.Parallel()

	refused := content.Refuse(content.ErrFieldShape, "field_shape_kind", "content: field shape", content.Details{
		"field": "doors", "kind": "number",
	})

	held, ok := content.DetailsOf(refused)
	if !ok {
		t.Fatalf("DetailsOf() ok = false, want the details readable")
	}
	if held["field"] != "doors" || held["kind"] != "number" {
		t.Errorf("details = %v, want the dynamic parts as data", held)
	}
}

func TestDetailsOfReportsAPlainError(t *testing.T) {
	t.Parallel()

	if _, ok := content.DetailsOf(content.ErrUnknownField); ok {
		t.Errorf("DetailsOf() ok = true, want a plain sentinel to carry none")
	}
}

func TestDetailsOfReadsThroughAWrap(t *testing.T) {
	t.Parallel()

	refused := content.Refuse(content.ErrUnknownField, "field_unknown",
		"content: unknown field: color", content.Details{"field": "color"})

	held, ok := content.DetailsOf(fmt.Errorf("server: saving the item: %w", refused))

	if !ok || held["field"] != "color" {
		t.Errorf("DetailsOf() = %v, %v, want the details found through a wrapping error", held, ok)
	}
}

func TestCodeOfNamesTheCondition(t *testing.T) {
	t.Parallel()

	refused := content.Refuse(content.ErrFieldShape, "field_shape_kind", "content: field shape", nil)

	code, ok := content.CodeOf(refused)

	if !ok || code != "field_shape_kind" {
		t.Errorf("CodeOf() = %q, %v, want the site's own condition named", code, ok)
	}
}

func TestCodeOfReportsAPlainError(t *testing.T) {
	t.Parallel()

	if _, ok := content.CodeOf(content.ErrUnknownField); ok {
		t.Errorf("CodeOf() ok = true, want a plain sentinel to name none")
	}
}

func TestAddressOutsideRouteWordNamesTheTypeTheWordTheCountAndTheFirstAddress(t *testing.T) {
	t.Parallel()

	err := content.AddressOutsideRouteWord("car", "vehicles", 4, "cars-sport/coupe")

	if !errors.Is(err, content.ErrAddressOutsideRouteWord) {
		t.Errorf("error = %v, want it to carry %v", err, content.ErrAddressOutsideRouteWord)
	}
	if code, _ := content.CodeOf(err); code != "address_outside_route_word" {
		t.Errorf("code = %q, want address_outside_route_word", code)
	}
	held, _ := content.DetailsOf(err)
	if held["type"] != "car" || held["word"] != "vehicles" || held["items"] != 4 ||
		held["path"] != "cars-sport/coupe" {
		t.Errorf("details = %v, want the type, its word, the four items and the first address named", held)
	}
	want := "content: an address of the type sits outside its route word: " +
		`car under "vehicles", 4 outside, first "cars-sport/coupe"`
	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestUnknownKindOrStatusNamesTheAllowedValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		code     string
		validate func() error
		sentinel error
		wantJSON string
	}{
		{
			code: "field_kind_unknown",
			validate: func() error {
				return content.Field{Key: "title", Label: "Title", Kind: "sonnet"}.Validate()
			},
			sentinel: content.ErrInvalidFieldKind,
			wantJSON: `{"allowed":["text","number","boolean","date","media","relation","choice",` +
				`"section","repeater","flexible","layout","backlinks","link"],"value":"sonnet"}`,
		},
		{
			code: "page_kind_unknown",
			validate: func() error {
				return content.Type{
					Key:           "article",
					SingularLabel: "Article",
					PluralLabel:   "Articles",
					PageKind:      "gallery",
				}.Validate()
			},
			sentinel: content.ErrInvalidPageKind,
			wantJSON: `{"allowed":["single","archive"],"value":"gallery"}`,
		},
		{
			code: "status_unknown",
			validate: func() error {
				_, err := content.ParseStatus("archived")
				return err
			},
			sentinel: content.ErrInvalidStatus,
			wantJSON: `{"allowed":["draft","pending","private","scheduled","published","trash","auto-draft"],` +
				`"value":"archived"}`,
		},
	}

	for _, test := range cases {
		t.Run(test.code, func(t *testing.T) {
			t.Parallel()

			err := test.validate()
			if !errors.Is(err, test.sentinel) {
				t.Fatalf("errors.Is(%v, %v) = false, want true", err, test.sentinel)
			}
			if err.Error() != test.sentinel.Error() {
				t.Errorf("Error() = %q, want %q", err.Error(), test.sentinel.Error())
			}

			code, ok := content.CodeOf(err)
			if !ok || code != test.code {
				t.Errorf("CodeOf() = %q, %v, want %q, true", code, ok, test.code)
			}

			details, ok := content.DetailsOf(err)
			if !ok {
				t.Fatalf("DetailsOf() ok = false, want true")
			}

			got, marshalErr := json.Marshal(details)
			if marshalErr != nil {
				t.Fatalf("json.Marshal(details) error = %v", marshalErr)
			}
			if string(got) != test.wantJSON {
				t.Errorf("details JSON = %s, want %s", got, test.wantJSON)
			}
		})
	}
}
