// SPDX-License-Identifier: Apache-2.0

package content_test

import (
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
)

func TestIsCanonicalFormRejectsAnAddressWrittenAnotherWay(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"", "pages", "//", "/pages/", "//pages", "/pages//about", "/.", "/./pages", "/pages/.", "/x/../pages", "/..",
		"/page/2/", "/page/./2", "/page/0/", "/page/1", "/page/01", "/page/02", "/page/0000000000000000000000000001",
		"/pages/page/1", "/pages/page/007", "/categories/news/page/1", "/page/2/page/1", "/page/page/01",
	} {
		if content.IsCanonicalForm(address) {
			t.Errorf("IsCanonicalForm(%q) = true, want false", address)
		}
	}
}

func TestIsCanonicalFormAcceptsAnAddressWrittenTheOneWay(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"/", "/pages", "/hello-world", "/pages/about", "/tokens.css", "/_astro/index.abc123.css", "/.well-known/x",
		"/page", "/page/2", "/page/10", "/pages/page/2", "/categories/news/page/20", "/pages/page", "/Page/1", "/a/b/1",
		"/a/b/07", "/1", "/07", "/page/0", "/page/00", "/page/-1", "/page/+1", "/page/+02", "/page/\U0000FF11",
		"/page/one", "/page/1x", "/page/99999999999999999999", "/page/099999999999999999999",
	} {
		if !content.IsCanonicalForm(address) {
			t.Errorf("IsCanonicalForm(%q) = false, want true", address)
		}
	}
}
