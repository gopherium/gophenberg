// SPDX-License-Identifier: Apache-2.0

package feed_test

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/plugins/feed"
	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

// channel is the RSS channel a reader parses out of the feed.
type channel struct {
	Title string `xml:"channel>title"`
	Link  string `xml:"channel>link"`
	Items []item `xml:"channel>item"`
}

// item is one entry of the parsed feed.
type item struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	GUID        string `xml:"guid"`
	IsPermaLink string `xml:"guid,attr"`
	PubDate     string `xml:"pubDate"`
}

// samplePost returns a published post carrying the given title and content.
func samplePost(title, content string) sdk.Item {
	return sdk.Item{
		ID:          sdk.ID{0x01, 0x9f, 0xb0, 0x00, 0x00, 0x00, 0x70, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01},
		Type:        "post",
		Slug:        "a-slug",
		Path:        "pages/nested/a-slug",
		Title:       title,
		Excerpt:     "An excerpt.",
		Content:     content,
		PublishedAt: time.Date(2026, 7, 20, 10, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 7, 20, 10, 0, 0, 0, time.UTC),
	}
}

// mustRegister registers the feed plugin over the given posts and settings.
func mustRegister(t *testing.T, posts sdk.ContentReader, settings sdk.Settings) sdk.Plugin {
	t.Helper()
	plugin, err := feed.Register(sdk.Deps{Content: posts, Settings: settings})
	if err != nil {
		t.Fatalf("Register() error = %v, want nil", err)
	}
	return plugin
}

// serveRequest asks the plugin for its feed with the given request and returns the response.
func serveRequest(t *testing.T, plugin sdk.Plugin, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	routes, ok := plugin.(interface{ Routes() http.Handler })
	if !ok {
		t.Fatal("plugin does not provide routes")
	}
	recorder := httptest.NewRecorder()
	routes.Routes().ServeHTTP(recorder, request)
	return recorder
}

// serve asks the plugin for its feed and returns the response.
func serve(t *testing.T, plugin sdk.Plugin) *httptest.ResponseRecorder {
	t.Helper()
	return serveRequest(t, plugin, httptest.NewRequest(http.MethodGet, "/rss.xml", nil))
}

// titleServed asks the plugin for its feed and returns the title of the channel it serves.
func titleServed(t *testing.T, plugin sdk.Plugin) string {
	t.Helper()
	var parsed channel
	if err := xml.Unmarshal(serve(t, plugin).Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	return parsed.Title
}

// checkRequests fails the test unless posts was asked for want, in order.
func checkRequests(t *testing.T, posts *sdktest.Content, want ...sdktest.ContentRequest) {
	t.Helper()
	if got := posts.Requests(); !slices.Equal(got, want) {
		t.Errorf("the feed asked for %+v, want %+v", got, want)
	}
}

func TestFeedReadsItsTitleAndPostCountOnEachRequest(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent()
	settings := sdktest.NewSettings(t, ".")
	settings.Set("title", "Field Notes")
	settings.Set("items", "5")
	plugin := mustRegister(t, posts, settings)

	firstTitle := titleServed(t, plugin)
	settings.Set("title", "Trail Notes")
	settings.Set("items", "3")
	secondTitle := titleServed(t, plugin)

	if firstTitle != "Field Notes" || secondTitle != "Trail Notes" {
		t.Errorf("the requests served %q and %q, want %q and the changed %q", firstTitle, secondTitle, "Field Notes",
			"Trail Notes")
	}
	checkRequests(t, posts, sdktest.ContentRequest{Type: "post", Limit: 5}, sdktest.ContentRequest{Type: "post", Limit: 3})
}

func TestFeedServesRSSAReaderCanParse(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent(samplePost("A Published Post", "<p>Body</p>"))
	response := serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if len(parsed.Items) != 1 || parsed.Items[0].Title != "A Published Post" {
		t.Errorf("items = %+v, want the published post", parsed.Items)
	}
	if got := response.Header().Get("Content-Type"); !strings.Contains(got, "xml") {
		t.Errorf("Content-Type = %q, want an xml type", got)
	}
}

func TestFeedNamesItsChannelAndLinksTheSite(t *testing.T) {
	t.Parallel()

	settings := sdktest.NewSettings(t, ".")
	settings.Set("title", "The Gophenberg Feed")

	response := serve(t, mustRegister(t, sdktest.NewContent(), settings))

	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if parsed.Title != "The Gophenberg Feed" {
		t.Errorf("channel title = %q, want %q", parsed.Title, "The Gophenberg Feed")
	}
	if parsed.Link != "http://example.com" {
		t.Errorf("channel link = %q, want %q", parsed.Link, "http://example.com")
	}
}

func TestFeedLinksEachItemAtItsFutureAddress(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent(samplePost("A Post", "<p>Body</p>"))
	response := serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))

	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if parsed.Items[0].Link != "http://example.com/pages/nested/a-slug" {
		t.Errorf("item link = %q, want %q", parsed.Items[0].Link, "http://example.com/pages/nested/a-slug")
	}
	if parsed.Items[0].GUID != "urn:uuid:019fb000-0000-7000-8000-000000000001" {
		t.Errorf("item guid = %q, want the urn form", parsed.Items[0].GUID)
	}
	if !strings.Contains(response.Body.String(), `isPermaLink="false"`) {
		t.Error("guid does not declare isPermaLink false")
	}
}

func TestFeedLinksCarryTheHostTheReaderDialed(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent(samplePost("A Post", "<p>Body</p>"))
	request := httptest.NewRequest(http.MethodGet, "/rss.xml", nil)
	request.Host = "localhost:8081"

	response := serveRequest(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")), request)

	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if parsed.Link != "http://localhost:8081" {
		t.Errorf("channel link = %q, want %q", parsed.Link, "http://localhost:8081")
	}
	if parsed.Items[0].Link != "http://localhost:8081/pages/nested/a-slug" {
		t.Errorf("item link = %q, want %q", parsed.Items[0].Link, "http://localhost:8081/pages/nested/a-slug")
	}
}

func TestFeedRejectsAHostLongerThanADomainNameAndPort(t *testing.T) {
	t.Parallel()

	longestDomainName := strings.Repeat(strings.Repeat("a", 63)+".", 3) + strings.Repeat("a", 61)
	cases := []struct {
		name       string
		host       string
		wantStatus int
	}{
		{name: "longest domain name, final dot and port", host: longestDomainName + ".:65535", wantStatus: http.StatusOK},
		{name: "one character more", host: longestDomainName + ".:655350", wantStatus: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			posts := sdktest.NewContent(samplePost("A Post", "<p>Body</p>"))
			request := httptest.NewRequest(http.MethodGet, "/rss.xml", nil)
			request.Host = tc.host

			response := serveRequest(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")), request)

			if response.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", response.Code, tc.wantStatus)
			}
		})
	}
}

func TestFeedInfersHTTPSFromATLSConnection(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent(samplePost("A Post", "<p>Body</p>"))
	request := httptest.NewRequest(http.MethodGet, "https://example.com/rss.xml", nil)

	response := serveRequest(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")), request)

	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if parsed.Link != "https://example.com" {
		t.Errorf("channel link = %q, want %q", parsed.Link, "https://example.com")
	}
}

func TestFeedHonorsTheForwardedProtocol(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent(samplePost("A Post", "<p>Body</p>"))
	request := httptest.NewRequest(http.MethodGet, "/rss.xml", nil)
	request.Host = "example.com"
	request.Header.Set("X-Forwarded-Proto", "https")

	response := serveRequest(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")), request)

	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if parsed.Link != "https://example.com" {
		t.Errorf("channel link = %q, want %q", parsed.Link, "https://example.com")
	}
	if parsed.Items[0].Link != "https://example.com/pages/nested/a-slug" {
		t.Errorf("item link = %q, want %q", parsed.Items[0].Link, "https://example.com/pages/nested/a-slug")
	}
}

func TestFeedTakesOnlyHTTPOrHTTPSFromTheForwardedProtocol(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		forwardedScheme string
		wantOrigin      string
	}{
		{name: "list of two proxies", forwardedScheme: "https, http", wantOrigin: "https://example.com"},
		{name: "capital letters", forwardedScheme: "HTTPS", wantOrigin: "https://example.com"},
		{name: "script", forwardedScheme: "javascript:alert(1)//", wantOrigin: "http://example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			posts := sdktest.NewContent(samplePost("A Post", `<a href="/another-post">Another</a>`))
			request := httptest.NewRequest(http.MethodGet, "/rss.xml", nil)
			request.Header.Set("X-Forwarded-Proto", tc.forwardedScheme)

			response := serveRequest(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")), request)

			var parsed channel
			if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
				t.Fatalf("parsing the feed: %v", err)
			}
			if want := tc.wantOrigin + "/pages/nested/a-slug"; parsed.Items[0].Link != want {
				t.Errorf("item link = %q, want %q", parsed.Items[0].Link, want)
			}
			want := `<a href="` + tc.wantOrigin + `/another-post">Another</a>`
			if parsed.Items[0].Description != want {
				t.Errorf("description = %q, want %q", parsed.Items[0].Description, want)
			}
		})
	}
}

func TestFeedStripsBlockCommentsFromTheContent(t *testing.T) {
	t.Parallel()

	content := "<!-- wp:paragraph -->\n<p>Body</p>\n<!-- /wp:paragraph -->\n\n" +
		"<!-- wp:heading {\"level\":3} -->\n<h3>Heading</h3>\n<!-- /wp:heading -->"
	posts := sdktest.NewContent(samplePost("A Post", content))

	response := serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))

	body := response.Body.String()
	if strings.Contains(body, "wp:") {
		t.Errorf("feed carries block comments, want them stripped: %s", body)
	}
	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	if !strings.Contains(parsed.Items[0].Description, "<p>Body</p>") {
		t.Errorf("description = %q, want it to keep the markup", parsed.Items[0].Description)
	}
	if !strings.Contains(parsed.Items[0].Description, "<h3>Heading</h3>") {
		t.Errorf("description = %q, want it to keep the heading", parsed.Items[0].Description)
	}
}

func TestFeedStripsDelimitersCarryingAnAngleBracket(t *testing.T) {
	t.Parallel()

	content := `<!-- wp:heading {"citation":"a > b"} --><h3>Heading</h3><!-- /wp:heading -->`
	posts := sdktest.NewContent(samplePost("A Post", content))

	response := serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))

	if body := response.Body.String(); strings.Contains(body, "wp:") {
		t.Errorf("feed carries block comments, want them stripped: %s", body)
	}
}

// descriptionServed returns the description the feed serves for a post holding the given content.
func descriptionServed(t *testing.T, content string) string {
	t.Helper()
	posts := sdktest.NewContent(samplePost("A Post", content))
	response := serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))
	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	return parsed.Items[0].Description
}

func TestFeedServesTheAddressesOfAPostInFull(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "picture from the media library",
			content: `<img src="/media/2026/07/photo.jpg" alt="Cats &amp; dogs"/>`,
			want:    `<img src="http://example.com/media/2026/07/photo.jpg" alt="Cats &amp; dogs"/>`,
		},
		{
			name:    "video with a poster",
			content: `<video controls="" poster="/media/a.jpg" src="/media/b.mp4"></video>`,
			want:    `<video controls="" poster="http://example.com/media/a.jpg" src="http://example.com/media/b.mp4"></video>`,
		},
		{
			name:    "link to another post",
			content: `<p>See <a href="/another-post?a=1&amp;b=2">another post</a>.</p>`,
			want:    `<p>See <a href="http://example.com/another-post?a=1&amp;b=2">another post</a>.</p>`,
		},
		{
			name:    "link to a place in the post",
			content: `<a href="#notes">Notes</a>`,
			want:    `<a href="http://example.com/pages/nested/a-slug#notes">Notes</a>`,
		},
		{
			name:    "address of another host without a scheme",
			content: `<img src="//cdn.example.org/a.jpg"/>`,
			want:    `<img src="http://cdn.example.org/a.jpg"/>`,
		},
		{
			name:    "address after a space",
			content: `<source src=" /media/b.mp4"/>`,
			want:    `<source src="http://example.com/media/b.mp4"/>`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := descriptionServed(t, tc.content); got != tc.want {
				t.Errorf("description = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFeedResolvesAddressesAgainstThePostThatHoldsThem(t *testing.T) {
	t.Parallel()

	content := `<a href="#notes">Notes</a>`
	firstPost, secondPost := samplePost("First", content), samplePost("Second", content)
	secondPost.Path = "another-post"
	request := httptest.NewRequest(http.MethodGet, "/rss.xml", nil)
	request.Host = "localhost:8081"

	response := serveRequest(t, mustRegister(t, sdktest.NewContent(firstPost, secondPost), sdktest.NewSettings(t, ".")),
		request)

	var parsed channel
	if err := xml.Unmarshal(response.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parsing the feed: %v", err)
	}
	for i, path := range []string{"pages/nested/a-slug", "another-post"} {
		want := `<a href="http://localhost:8081/` + path + `#notes">Notes</a>`
		if parsed.Items[i].Description != want {
			t.Errorf("description of post %d = %q, want %q", i, parsed.Items[i].Description, want)
		}
	}
}

func TestFeedServesOtherMarkupAsWritten(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
	}{
		{name: "full address", content: `<a href='mailto:a@example.org'>Mail</a><IMG src=https://example.org/a/../b.jpg>`},
		{name: "empty address", content: `<video controls poster=""></video>`},
		{name: "address with a bad escape", content: `<video controls poster="/media/100%.jpg"></video>`},
		{name: "list of picture sizes", content: `<img srcset="/media/a.jpg 1x, /media/b.jpg 2x">`},
		{name: "text that looks like a tag", content: `<!-- <a href="/b"> --><pre>&lt;a href="/b"&gt; &nbsp;1 < 2</pre>`},
		{name: "tag cut short", content: `<p>Body</p><a href="/another-post`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := descriptionServed(t, tc.content); got != tc.content {
				t.Errorf("description = %q, want %q", got, tc.content)
			}
		})
	}
}

func TestFeedAsksOnlyForPublishedPostsUpToItsCap(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent()

	serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))

	checkRequests(t, posts, sdktest.ContentRequest{Type: "post", Limit: 20})
}

func TestFeedTakesTheCapFromItsSettings(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent()
	settings := sdktest.NewSettings(t, ".")
	settings.Set("items", "5")

	serve(t, mustRegister(t, posts, settings))

	checkRequests(t, posts, sdktest.ContentRequest{Type: "post", Limit: 5})
}

func TestFeedReportsPostsItCouldNotRead(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent()
	posts.FailReads(errors.New("database down"))

	response := serve(t, mustRegister(t, posts, sdktest.NewSettings(t, ".")))

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
}

// breakingWriter is a response writer refusing to carry a body.
type breakingWriter struct {
	header http.Header
}

// Header returns the headers the writer collected.
func (w *breakingWriter) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}

// Write refuses whatever it is handed.
func (w *breakingWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("connection gone")
}

// WriteHeader accepts the status.
func (w *breakingWriter) WriteHeader(_ int) {}

func TestFeedGivesUpOnAReaderThatWentAway(t *testing.T) {
	t.Parallel()

	posts := sdktest.NewContent(samplePost("A Post", "<p>Body</p>"))
	plugin := mustRegister(t, posts, sdktest.NewSettings(t, "."))
	routes, ok := plugin.(interface{ Routes() http.Handler })
	if !ok {
		t.Fatal("plugin does not provide routes")
	}

	routes.Routes().ServeHTTP(&breakingWriter{}, httptest.NewRequest(http.MethodGet, "/rss.xml", nil))
}

func TestFeedLeavesItsAddressReachableWithoutASession(t *testing.T) {
	t.Parallel()

	plugin := mustRegister(t, sdktest.NewContent(), sdktest.NewSettings(t, "."))

	public, ok := plugin.(interface{ PublicPaths() []string })
	if !ok {
		t.Fatal("plugin does not declare public paths")
	}
	if paths := public.PublicPaths(); len(paths) != 1 || paths[0] != "/rss.xml" {
		t.Errorf("PublicPaths() = %v, want [/rss.xml]", paths)
	}
}
