// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"context"
	"testing"
)

// siteContent is a content reader the way a site builds one, sealed by HostOnly.
type siteContent struct {
	HostOnly
}

// ListPublished answers one item of the asked type.
func (siteContent) ListPublished(_ context.Context, contentType string, _ int) ([]Item, error) {
	return []Item{{Type: contentType}}, nil
}

func TestASiteLendsAContentReaderByEmbeddingHostOnly(t *testing.T) {
	t.Parallel()

	deps := Deps{Content: siteContent{}}
	deps.Content.hostOnly()

	items, err := deps.Content.ListPublished(t.Context(), "post", 1)

	if err != nil || len(items) != 1 || items[0].Type != "post" {
		t.Errorf("ListPublished(post, 1) = %+v, %v, want the one post the site answers", items, err)
	}
}
