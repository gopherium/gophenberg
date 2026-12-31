// SPDX-License-Identifier: Apache-2.0

// Package feed serves the published posts as an RSS channel.
package feed

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/gopherium/gophenberg/sdk"
)

// pluginID names the plugin in the manifest and the host.
const pluginID = "feed"

// feedPath is the namespace relative address the channel is served at.
const feedPath = "/rss.xml"

// titleSetting is the key of the setting that names the channel.
const titleSetting = "title"

// itemsSetting is the key of the setting that caps the posts a channel carries.
const itemsSetting = "items"

// postType is the type of post the channel carries.
const postType = "post"

// maxHostLength is the most characters a domain name and its port hold.
const maxHostLength = 259

// blockComment matches the delimiters the editor wraps blocks in.
var blockComment = regexp.MustCompile(`<!-- /?wp:[\s\S]*?-->`)

// addressAttributes are the attributes that hold the address of a link, a picture, a video or a sound.
var addressAttributes = []string{"href", "src", "poster"}

// plugin serves published posts as an RSS channel.
type plugin struct {
	posts    sdk.ContentReader
	settings sdk.Settings
}

// Register returns the feed plugin, which reads its settings on each request.
func Register(deps sdk.Deps) (sdk.Plugin, error) {
	return &plugin{posts: deps.Content, settings: deps.Settings}, nil
}

// ID returns the plugin's identifier.
func (p *plugin) ID() string {
	return pluginID
}

// Start readies the plugin.
func (p *plugin) Start(_ context.Context) error {
	return nil
}

// Stop releases what the plugin holds.
func (p *plugin) Stop(_ context.Context) error {
	return nil
}

// PublicPaths returns the addresses served without a session.
func (p *plugin) PublicPaths() []string {
	return []string{feedPath}
}

// Routes returns the handler serving the channel.
func (p *plugin) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+feedPath, p.serveFeed)
	return mux
}

// HeadTags links the channel from the head of every page, titled with the site's name.
func (p *plugin) HeadTags(_ context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
	return []sdk.HeadTag{{Tag: "link", Attrs: []sdk.Attr{
		{Key: "rel", Value: "alternate"}, {Key: "type", Value: "application/rss+xml"},
		{Key: "title", Value: page.SiteTitle}, {Key: "href", Value: sdk.PluginRoutesPrefix + pluginID + feedPath},
	}}}, nil
}

// originOf returns the scheme and host the request reached the site under.
func originOf(r *http.Request) *url.URL {
	firstScheme, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	scheme := strings.ToLower(strings.TrimSpace(firstScheme))
	if scheme != "http" && scheme != "https" {
		scheme = "http"
		if r.TLS != nil {
			scheme = "https"
		}
	}
	return &url.URL{Scheme: scheme, Host: r.Host}
}

// serveFeed writes the published posts as an RSS channel.
func (p *plugin) serveFeed(w http.ResponseWriter, r *http.Request) {
	if len(r.Host) > maxHostLength {
		http.Error(w, "host too long", http.StatusBadRequest)
		return
	}
	posts, err := p.posts.ListPublished(r.Context(), postType, p.settings.Count(itemsSetting))
	if err != nil {
		http.Error(w, "feed unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	if err := xml.NewEncoder(w).Encode(p.channelOf(originOf(r), posts)); err != nil {
		return
	}
}

// rss is the document a reader parses.
type rss struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

// rssChannel carries the channel metadata and its items.
type rssChannel struct {
	Title string    `xml:"title"`
	Link  string    `xml:"link"`
	Items []rssItem `xml:"item"`
}

// rssItem is one published post as the channel carries it.
type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	Description string  `xml:"description"`
	GUID        rssGUID `xml:"guid"`
	PubDate     string  `xml:"pubDate"`
}

// rssGUID identifies a post without pointing at a page.
type rssGUID struct {
	IsPermaLink string `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

// channelOf returns the channel carrying the given posts under the given origin.
func (p *plugin) channelOf(origin *url.URL, posts []sdk.Item) rss {
	items := make([]rssItem, len(posts))
	for i, published := range posts {
		items[i] = rssItem{
			Title:       published.Title,
			Link:        origin.String() + "/" + published.Path,
			Description: withFullAddresses(stripBlockComments(published.Content), origin.JoinPath(published.Path)),
			GUID:        rssGUID{IsPermaLink: "false", Value: "urn:uuid:" + published.ID.String()},
			PubDate:     published.PublishedAt.Format(time.RFC1123Z),
		}
	}
	return rss{
		Version: "2.0",
		Channel: rssChannel{Title: p.settings.Text(titleSetting), Link: origin.String(), Items: items},
	}
}

// stripBlockComments returns content without the delimiters the editor wraps blocks in.
func stripBlockComments(content string) string {
	return strings.TrimSpace(blockComment.ReplaceAllString(content, ""))
}

// withFullAddresses returns markup whose relative addresses are resolved against the address of its post.
func withFullAddresses(markup string, postAddress *url.URL) string {
	var fullMarkup strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(markup))
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		tokenText := string(tokens.Raw())
		token := tokens.Token()
		for i, attribute := range token.Attr {
			if address := fullAddress(attribute, postAddress); address != attribute.Val {
				token.Attr[i].Val = address
				tokenText = token.String()
			}
		}
		fullMarkup.WriteString(tokenText)
	}
	return fullMarkup.String() + string(tokens.Raw())
}

// fullAddress returns the value of an attribute, resolved against the address of the post if it is a relative address.
func fullAddress(attribute html.Attribute, postAddress *url.URL) string {
	if attribute.Val == "" || !slices.Contains(addressAttributes, attribute.Key) {
		return attribute.Val
	}
	address, err := url.Parse(strings.TrimSpace(attribute.Val))
	if err != nil || address.IsAbs() {
		return attribute.Val
	}
	return postAddress.ResolveReference(address).String()
}
