// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"context"
	"testing"
)

// siteRegistrar is a type registrar the way a site builds one, sealed by HostOnly.
type siteRegistrar struct {
	HostOnly
	keys []string
}

// DeclareType keeps the key of the type.
func (r *siteRegistrar) DeclareType(_ context.Context, declaration TypeDeclaration) error {
	r.keys = append(r.keys, declaration.Key)
	return nil
}

// DeclareGroup keeps the key of the group.
func (r *siteRegistrar) DeclareGroup(_ context.Context, declaration GroupDeclaration) error {
	r.keys = append(r.keys, declaration.Key)
	return nil
}

// DeclareField keeps the key of the field after the key of its group.
func (r *siteRegistrar) DeclareField(_ context.Context, groupKey string, declaration FieldDeclaration) error {
	r.keys = append(r.keys, groupKey+"/"+declaration.Key)
	return nil
}

func TestASiteHandsATypeRegistrarByEmbeddingHostOnly(t *testing.T) {
	t.Parallel()

	registrar := &siteRegistrar{}
	var types TypeRegistrar = registrar
	types.hostOnly()

	err := types.DeclareType(t.Context(), TypeDeclaration{Key: "event"})

	if err != nil || len(registrar.keys) != 1 || registrar.keys[0] != "event" {
		t.Errorf("DeclareType(event) = %v with the keys %q, want the one type declared", err, registrar.keys)
	}
}
