// SPDX-License-Identifier: Apache-2.0

package contenttest

import (
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
)

// definitionSweepCases are the cases over the values a definition import sweeps or keeps.
var definitionSweepCases = []Case{
	{"ImportSweepsTheValuesOfAFieldTheAdminGaveUp", importSweepsTheValuesOfAFieldTheAdminGaveUp},
	{"ImportKeepsTheValuesOfAFieldNobodyConfirmed", importKeepsTheValuesOfAFieldNobodyConfirmed},
}

// withoutTheField returns the exported envelope with the named field dropped from its group.
func withoutTheField(t *testing.T, registry *content.Registry, group, key string) definitions.Envelope {
	t.Helper()
	envelope, err := definitions.Export(t.Context(), registry)
	if err != nil {
		t.Fatalf("Export() error = %v, want nil", err)
	}
	for i := range envelope.Groups {
		if envelope.Groups[i].Key != group {
			continue
		}
		kept := make([]definitions.FieldDefinition, 0, len(envelope.Groups[i].Fields))
		for _, f := range envelope.Groups[i].Fields {
			if f.Key != key {
				kept = append(kept, f)
			}
		}
		envelope.Groups[i].Fields = kept
		return envelope
	}
	t.Fatalf("the export holds no group %q", group)
	return definitions.Envelope{}
}

// importSweepsTheValuesOfAFieldTheAdminGaveUp sweeps the values of a field the admin confirmed giving up.
func importSweepsTheValuesOfAFieldTheAdminGaveUp(t *testing.T, stores Stores) {
	author := stores.AddAuthor(t, DefaultAuthor)
	DeclareTypedField(t, stores.Types, "post", "color")
	registry := content.NewRegistry(stores.Types)
	post := MustCreate(t, stores.Content, "Hello world", author)
	post.Fields = content.Values{"color": "red"}
	post.UpdatedAt = time.Now().UTC()
	if _, err := stores.Content.Update(t.Context(), post, post.CreatedAt, nil, 0); err != nil {
		t.Fatalf("storing the value: %v, want nil", err)
	}
	envelope := withoutTheField(t, registry, "post-fields", "color")

	if _, err := definitions.Apply(t.Context(), registry, definitions.Import{
		Envelope: envelope,
		Confirm:  []definitions.DefinitionKey{{Subject: "field", Key: "color", Group: "post-fields"}},
	}); err != nil {
		t.Fatalf("Apply() error = %v, want nil", err)
	}

	storedPost, err := stores.Content.ByID(t.Context(), post.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v, want nil", err)
	}
	if _, hasColor := storedPost.Fields["color"]; hasColor {
		t.Errorf("fields = %v, want the value swept with the field the admin gave up", storedPost.Fields)
	}
}

// importKeepsTheValuesOfAFieldNobodyConfirmed keeps the values of a dropped field while nobody confirmed the loss.
func importKeepsTheValuesOfAFieldNobodyConfirmed(t *testing.T, stores Stores) {
	author := stores.AddAuthor(t, DefaultAuthor)
	DeclareTypedField(t, stores.Types, "post", "color")
	registry := content.NewRegistry(stores.Types)
	post := MustCreate(t, stores.Content, "Hello world", author)
	post.Fields = content.Values{"color": "red"}
	post.UpdatedAt = time.Now().UTC()
	if _, err := stores.Content.Update(t.Context(), post, post.CreatedAt, nil, 0); err != nil {
		t.Fatalf("storing the value: %v, want nil", err)
	}
	envelope := withoutTheField(t, registry, "post-fields", "color")

	if _, err := definitions.Apply(t.Context(), registry, definitions.Import{Envelope: envelope}); err != nil {
		t.Fatalf("Apply() error = %v, want nil", err)
	}

	storedPost, err := stores.Content.ByID(t.Context(), post.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v, want nil", err)
	}
	if storedPost.Fields["color"] != "red" {
		t.Errorf("fields = %v, want the value standing while nobody confirmed the loss", storedPost.Fields)
	}
}
