// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/server"
)

// listingThemedServer returns a themed server storing 26 posts, a category at categories/news and the extra content.
func listingThemedServer(t *testing.T, theme server.Theme, extraContent ...content.Content) http.Handler {
	t.Helper()

	posts := newFakePostStore()
	now := time.Now().UTC()
	for i := range 25 {
		posts.add(publishedFixture(t, fmt.Sprintf("post-%02d", i+1), blockMarkup, now.Add(-time.Duration(i)*time.Minute)))
	}
	posts.add(publishedFixture(t, "hello-world", blockMarkup, now))
	for _, item := range extraContent {
		posts.add(item)
	}
	news := publishedFixture(t, "categories/news", blockMarkup, now)
	news.Type, news.Path, news.Slug = "category", "categories/news", "news"
	posts.add(news)

	types := newFakeTypeStore()
	types.register(content.Type{
		Key: "page", PluralLabel: "Pages", RouteWord: "pages", Hierarchical: true, Active: true,
	})
	types.register(content.Type{
		Key: "category", PluralLabel: "Categories", RouteWord: "categories",
		PageKind: content.PageKindArchive, Active: true,
	})

	return server.NewServer(server.Config{
		Users:        newFakeUserStore(),
		Content:      posts,
		Types:        types,
		SiteTitle:    "A Test Site",
		Version:      "1.2.3",
		Theme:        theme,
		ThemeTimeout: time.Minute,
		Web: fstest.MapFS{
			"index.html": {Data: []byte("<!doctype html><title>Admin</title>")},
		},
	})
}

// countingThemeUpstream returns a theme upstream that counts its hits.
func countingThemeUpstream(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()

	return themeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("themed answer for " + r.URL.Path))
	})
}

func TestThemedSiteSendsAListingPageToTheOneAddressItAnswersAt(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: true})

	for _, tc := range []struct {
		address string
		want    string
	}{
		{"/page/1", "/"},
		{"/page/01", "/"},
		{"/page/02", "/page/2"},
		{"/page/1?utm_source=feed", "/?utm_source=feed"},
		{"/pages/page/1", "/pages"},
		{"/pages/", "/pages"},
		{"/pages/page/2/", "/pages/page/2"},
		{"/page/2/", "/page/2"},
		{"/pages/page/007", "/pages/page/7"},
		{"/categories/news/", "/categories/news"},
		{"/categories/news/page/1", "/categories/news"},
		{"/categories/news/page/03", "/categories/news/page/3"},
	} {
		hitsBefore := hits.Load()
		recorder := doRequest(t, handler, http.MethodGet, tc.address, "")

		if recorder.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s status = %d, want %d", tc.address, recorder.Code, http.StatusMovedPermanently)
		}
		if got := recorder.Header().Get("Location"); got != tc.want {
			t.Errorf("GET %s Location = %q, want %q", tc.address, got, tc.want)
		}
		if got := hits.Load(); got != hitsBefore {
			t.Errorf("GET %s reached the theme %d times, want the redirect to answer first", tc.address, got-hitsBefore)
		}
	}
}

func TestThemedSiteSendsNothingButTheRedirect(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: true})

	recorder := doRequest(t, handler, http.MethodGet, "/page/1?utm_source=feed", "")

	if recorder.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /page/1 status = %d, want %d", recorder.Code, http.StatusMovedPermanently)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("GET /page/1 body = %q, want none", recorder.Body.String())
	}
}

func TestThemedSiteRedirectsOnlyAReadOfAListingPage(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: true})

	headResponse := doRequest(t, handler, http.MethodHead, "/page/1", "")
	if headResponse.Code != http.StatusMovedPermanently {
		t.Errorf("HEAD /page/1 status = %d, want %d", headResponse.Code, http.StatusMovedPermanently)
	}
	if got := headResponse.Header().Get("Location"); got != "/" {
		t.Errorf("HEAD /page/1 Location = %q, want %q", got, "/")
	}

	hitsBefore := hits.Load()
	postResponse := doRequest(t, handler, http.MethodPost, "/page/1", "")
	if postResponse.Code == http.StatusMovedPermanently {
		t.Errorf("POST /page/1 status = %d, want it passed through to the theme", postResponse.Code)
	}
	if got := hits.Load(); got == hitsBefore {
		t.Errorf("POST /page/1 never reached the theme, want it passed through")
	}
}

func TestThemedSiteKeepsTheAddressesAListingAlreadyAnswersAt(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: true})

	for _, address := range []string{
		"/", "/page/2", "/pages", "/pages/page/2", "/hello-world", "/tokens.css",
	} {
		hitsBefore := hits.Load()
		recorder := doRequest(t, handler, http.MethodGet, address, "")

		if recorder.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", address, recorder.Code, http.StatusOK)
		}
		if !strings.Contains(recorder.Body.String(), "themed answer for ") {
			t.Errorf("GET %s body = %q, want the theme's answer", address, recorder.Body.String())
		}
		if got := hits.Load(); got == hitsBefore {
			t.Errorf("GET %s never reached the theme, want it served by the theme", address)
		}
	}
}

func TestThemedSiteKeepsAnItemStoredAtAPageNumberAddress(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	nestedPage := publishedFixture(t, "pages/page/1", blockMarkup, time.Now().UTC())
	nestedPage.Type, nestedPage.Path = "page", "pages/page/1"
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: true}, nestedPage)

	recorder := doRequest(t, handler, http.MethodGet, "/pages/page/1", "")

	if recorder.Code != http.StatusOK {
		t.Errorf("GET /pages/page/1 status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), "themed answer for ") {
		t.Errorf("GET /pages/page/1 body = %q, want the theme's answer", recorder.Body.String())
	}
	if got := hits.Load(); got == 0 {
		t.Errorf("GET /pages/page/1 never reached the theme, want the stored item served by the theme")
	}
}

func TestThemedSiteSendsNoStoreOnACanonicalRedirectWhileTheThemeIsDown(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: false})

	recorder := doRequest(t, handler, http.MethodGet, "/pages/", "")

	if recorder.Code != http.StatusMovedPermanently {
		t.Errorf("GET /pages/ status = %d, want %d", recorder.Code, http.StatusMovedPermanently)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET /pages/ Cache-Control = %q, want %q", got, "no-store")
	}
}

func TestThemedSiteLeavesACanonicalRedirectCacheableWhileTheThemeIsHealthy(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	upstream := countingThemeUpstream(t, &hits)
	handler := listingThemedServer(t, stubTheme{target: upstream.URL, healthy: true})

	recorder := doRequest(t, handler, http.MethodGet, "/pages/", "")

	if recorder.Code != http.StatusMovedPermanently {
		t.Errorf("GET /pages/ status = %d, want %d", recorder.Code, http.StatusMovedPermanently)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "" {
		t.Errorf("GET /pages/ Cache-Control = %q, want empty", got)
	}
}
