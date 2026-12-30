// SPDX-License-Identifier: Apache-2.0

package publicsite_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/publicsite"
)

// lookupCountingReader counts how often its reader is asked for a published item by path.
type lookupCountingReader struct {
	publicsite.Reader
	lookups int
}

// PublishedByPath counts the lookup and answers as the reader does.
func (r *lookupCountingReader) PublishedByPath(ctx context.Context, path string) (content.Content, error) {
	r.lookups++
	return r.Reader.PublishedByPath(ctx, path)
}

// themeAnswer is what the theme behind the redirect answers with, in front of the address it was asked.
const themeAnswer = "themed answer for "

// themeBehindRedirect returns a theme behind the redirect, and the reader the redirect looks addresses up in.
func themeBehindRedirect(reader publicsite.Reader) (http.Handler, *lookupCountingReader) {
	theme := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(themeAnswer + r.URL.Path))
	})
	countingReader := &lookupCountingReader{Reader: reader}
	return publicsite.CanonicalRedirect(content.NewResolver(countingReader, fakeTypes{}))(theme), countingReader
}

// contentOfEachKind returns a published post, page and category.
func contentOfEachKind() []content.Content {
	return []content.Content{
		storedAt(content.TypePost, "Hello World", "hello-world"),
		storedAt("page", "About", "pages/about"),
		storedAt("category", "News", "categories/news"),
	}
}

func TestCanonicalRedirectSendsAListingToTheOneAddressItAnswersAt(t *testing.T) {
	t.Parallel()

	handler, _ := themeBehindRedirect(&fakeReader{posts: contentOfEachKind()})

	for _, tc := range []struct {
		address string
		want    string
	}{
		{"/page/1", "/"},
		{"/page/02?utm_source=feed", "/page/2?utm_source=feed"},
		{"//", "/"},
		{"/.", "/"},
		{"/pages/", "/pages"},
		{"/pages/page/1", "/pages"},
		{"/pages//page/2", "/pages/page/2"},
		{"/pages/.", "/pages"},
		{"/pages/%2E", "/pages"},
		{"/pages/./page/2", "/pages/page/2"},
		{"/x/../pages", "/pages"},
		{"/categories/news/page/03", "/categories/news/page/3"},
		{"/categories/news/.", "/categories/news"},
	} {
		recorder := get(t, handler, tc.address)

		if recorder.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s status = %d, want %d", tc.address, recorder.Code, http.StatusMovedPermanently)
		}
		if got := recorder.Header().Get("Location"); got != tc.want {
			t.Errorf("GET %s Location = %q, want %q", tc.address, got, tc.want)
		}
		if recorder.Body.Len() != 0 {
			t.Errorf("GET %s body = %q, want none", tc.address, recorder.Body.String())
		}
	}
}

func TestCanonicalRedirectSendsAPostOrPageToTheOneAddressItAnswersAt(t *testing.T) {
	t.Parallel()

	handler, _ := themeBehindRedirect(&fakeReader{posts: contentOfEachKind()})

	for _, tc := range []struct {
		address string
		want    string
	}{
		{"/hello-world/", "/hello-world"},
		{"//hello-world?utm_source=feed", "/hello-world?utm_source=feed"},
		{"/hello-world/.", "/hello-world"},
		{"/hello-world/page/1", "/hello-world"},
		{"/hello-world/page/02", "/hello-world"},
		{"/hello-world/page/2/", "/hello-world"},
		{"/pages//about", "/pages/about"},
		{"/pages/about/page/1", "/pages/about"},
	} {
		recorder := get(t, handler, tc.address)

		if recorder.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s status = %d, want %d", tc.address, recorder.Code, http.StatusMovedPermanently)
		}
		if got := recorder.Header().Get("Location"); got != tc.want {
			t.Errorf("GET %s Location = %q, want %q", tc.address, got, tc.want)
		}
	}
}

func TestCanonicalRedirectMovesAnAddressAsTheSiteDoes(t *testing.T) {
	t.Parallel()

	reader := &fakeReader{posts: contentOfEachKind()}
	site := publicsite.New(publicsite.Config{Content: reader, Types: fakeTypes{}})
	handler, _ := themeBehindRedirect(reader)

	for _, address := range []string{
		"/", "/page/1", "/page/01", "/page/2", "/page/02", "/page/0", "/page/+2",
		"/pages", "/pages/page/1", "/pages/page/2", "/pages/page/02", "/pages/page/0", "/pages/page",
		"/categories/news", "/categories/news/page/1", "/categories/news/page/2", "/categories/news/page/02",
		"/hello-world", "/hello-world/page/1", "/hello-world/page/02", "/hello-world/page/0",
		"/pages/about", "/pages/about/page/1", "/pages/about/page/01",
		"/categories", "/nowhere", "/nowhere/page/1",
	} {
		for _, spelling := range []string{"%s", "%s/", "%s//", "/%s", "%s/.", "%s/./", "/.%s", "/x/..%s", "%s/x/.."} {
			requestTarget := fmt.Sprintf(spelling, address)
			siteResponse, response := get(t, site, requestTarget), get(t, handler, requestTarget)

			wantCode, wantLocation := http.StatusOK, ""
			if siteResponse.Code == http.StatusMovedPermanently {
				wantCode, wantLocation = siteResponse.Code, siteResponse.Header().Get("Location")
			}
			if got := response.Header().Get("Location"); response.Code != wantCode || got != wantLocation {
				t.Errorf("GET %s = %d to %q, want %d to %q", requestTarget, response.Code, got, wantCode, wantLocation)
			}
		}
	}
}

func TestCanonicalRedirectLooksNoAddressUpThatIsWrittenTheOneWay(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		method  string
		address string
	}{
		{http.MethodGet, "/"},
		{http.MethodGet, "/page/2"},
		{http.MethodGet, "/pages"},
		{http.MethodHead, "/pages/page/2"},
		{http.MethodGet, "/categories/news/page/2"},
		{http.MethodGet, "/hello-world"},
		{http.MethodGet, "/hello-world/page/2"},
		{http.MethodGet, "/_astro/index.abc123.css"},
		{http.MethodGet, "/page/0"},
		{http.MethodGet, "/page/+1"},
		{http.MethodPost, "/pages/"},
		{http.MethodDelete, "/page/1"},
	} {
		handler, reader := themeBehindRedirect(&fakeReader{posts: contentOfEachKind()})
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.address, nil))

		if got := recorder.Body.String(); got != themeAnswer+tc.address {
			t.Errorf("%s %s body = %q, want %q", tc.method, tc.address, got, themeAnswer+tc.address)
		}
		if reader.lookups != 0 {
			t.Errorf("%s %s took %d lookups, want none", tc.method, tc.address, reader.lookups)
		}
	}
}

func TestCanonicalRedirectLeavesTheThemeWhatItCannotMove(t *testing.T) {
	t.Parallel()

	readErr := errors.New("database down")
	for name, tc := range map[string]struct {
		reader  publicsite.Reader
		address string
		lookups int
	}{
		"a store that fails": {&fakeReader{readErr: readErr}, "/pages/", 1},
		"a store that fails at the one address": {
			&failingAt{fakeReader: &fakeReader{}, path: "pages/page/2", err: readErr}, "/pages/page/02", 2,
		},
		"an address holding nothing": {&fakeReader{}, "/nowhere/", 1},
		"another item at the one address": {
			&fakeReader{posts: []content.Content{storedAt("page", "Two", "pages/page/2")}}, "/pages/page/02", 2,
		},
		"an item stored at page 1": {
			&fakeReader{posts: []content.Content{storedAt("page", "One", "pages/page/1")}}, "/pages/page/1", 1,
		},
	} {
		handler, reader := themeBehindRedirect(tc.reader)

		recorder := get(t, handler, tc.address)

		if got := recorder.Body.String(); recorder.Code != http.StatusOK || got != themeAnswer+tc.address {
			t.Errorf("%s at %s = %d %q, want the theme's answer", name, tc.address, recorder.Code, got)
		}
		if reader.lookups != tc.lookups {
			t.Errorf("%s at %s took %d lookups, want %d", name, tc.address, reader.lookups, tc.lookups)
		}
	}
}
