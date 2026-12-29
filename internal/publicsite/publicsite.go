// SPDX-License-Identifier: Apache-2.0

// Package publicsite renders published content as the built-in public site.
package publicsite

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/headtag"
	"github.com/gopherium/gophenberg/internal/i18n"
	"github.com/gopherium/gophenberg/internal/publichtml"
	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/sdk"
)

//go:embed templates
var files embed.FS

// defaultTitle names the site when the configuration names none.
const defaultTitle = "Gophenberg"

// dateAttr is how a machine reads a publication date.
const dateAttr = time.DateOnly

// notFoundTitle names the missing page in the document title.
var notFoundTitle = i18n.Msgid("Not found")

var (
	indexTemplate    = template.Must(template.ParseFS(files, "templates/shell.html", "templates/index.html"))
	postTemplate     = template.Must(template.ParseFS(files, "templates/shell.html", "templates/content.html"))
	notFoundTemplate = template.Must(template.ParseFS(files, "templates/shell.html", "templates/notfound.html"))
	termTemplate     = template.Must(template.ParseFS(files, "templates/shell.html", "templates/term.html"))
)

// Reader reads the published content the site serves.
type Reader interface {
	List(ctx context.Context, f content.Filter) ([]content.ListedItem, int, error)
	PublishedByPath(ctx context.Context, path string) (content.Content, error)
	RelatedTo(ctx context.Context, target uuid.UUID, page, perPage int) ([]content.Content, int, error)
}

// Config carries what the site renders with.
type Config struct {
	// Content reads the published content the site shows.
	Content Reader
	// Locale answers the language the site chose for itself. Nil leaves the site in en-US.
	Locale SiteLocale
	// Types answers which content type an address belongs to.
	Types content.TypeReader
	// Title names the site in its chrome.
	Title string
	// Version is the application version the pages report.
	Version string
	// Head answers the tags plugins add to the head of each page. Nil adds none.
	Head HeadSource
	// BeforeRedirect, when set, runs just before a canonical redirect is
	// sent, so the caller can stamp headers the redirect must carry.
	BeforeRedirect func(w http.ResponseWriter, r *http.Request)
}

// SiteLocale answers the language the site chose for itself.
type SiteLocale interface {
	Lookup(ctx context.Context, key string) (string, bool, error)
}

// HeadSource answers the checked tags plugins add to the head of a page.
type HeadSource interface {
	Heads() bool
	HeadTags(ctx context.Context, page sdk.PageMeta) []sdk.HeadTag
}

// Shell is the chrome every page carries.
type Shell struct {
	SiteTitle string
	Title     string
	Generator string
	Lang      string
	T         *i18n.Translator
	Head      template.HTML
}

// summary is a published post as a listing shows it.
type summary struct {
	Title    string
	URL      string
	Excerpt  string
	DateText string
	DateAttr string
}

// detail is a published post as its own page shows it.
type detail struct {
	Title    string
	DateText string
	DateAttr string
	Content  template.HTML
}

// listData is what a listing page renders with.
type listData struct {
	Shell
	Posts []summary
	Older string
	Newer string
}

// detailData is what a single post page renders with.
type detailData struct {
	Shell
	Post detail
}

// termData is what a term page renders with, the item and what points at it.
type termData struct {
	Shell
	Post  detail
	Posts []summary
	Older string
	Newer string
}

// site serves published content as HTML pages.
type site struct {
	posts     Reader
	addresses *content.Resolver
	title     string
	generator string
	locale    SiteLocale
	head      HeadSource
}

// TitleOf returns the site title configured, or the default one when it is empty.
func TitleOf(configured string) string {
	if configured == "" {
		return defaultTitle
	}
	return configured
}

// New returns the handler serving the built-in public site.
func New(cfg Config) http.Handler {
	return &site{
		posts:     cfg.Content,
		addresses: content.NewResolver(cfg.Content, cfg.Types),
		title:     TitleOf(cfg.Title),
		generator: version.Generator(cfg.Version),
		locale:    cfg.Locale,
		head:      cfg.Head,
	}
}

// ServeHTTP renders the page the request addresses.
func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	held, err := s.addresses.Resolve(r.Context(), r.URL.Path)
	if errors.Is(err, content.ErrNotFound) {
		if moved := pagedItemTarget(r, err); moved != "" {
			serveRedirect(w, r, moved)
			return
		}
		s.serveNotFound(w, r)
		return
	}
	if err != nil {
		serveError(w)
		return
	}
	if moved := s.redirectTarget(r, held); moved != "" {
		serveRedirect(w, r, moved)
		return
	}
	if held.Kind == content.KindItem {
		s.serveItem(w, r, held.Item)
		return
	}
	if held.Kind == content.KindArchive {
		s.serveList(w, r, held.Type, held.Page)
		return
	}
	s.serveTerm(w, r, held)
}

// redirectTarget returns the one address a read moves to, empty when it stays where it was asked.
func (s *site) redirectTarget(r *http.Request, held content.Address) string {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return ""
	}
	canonical := canonicalAddress(held)
	if canonical == r.URL.Path {
		return ""
	}
	there, err := s.addresses.Resolve(r.Context(), canonical)
	if err != nil || !sameListing(there, held) {
		return ""
	}
	return canonical
}

// pagedItemTarget returns the plain address of the post or page a read asks a page number of, empty when there is none.
func pagedItemTarget(r *http.Request, miss error) string {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return ""
	}
	var paged *content.PagedItemError
	if !errors.As(miss, &paged) {
		return ""
	}
	return "/" + paged.Item.Path
}

// canonicalAddress returns the one address a post, page or listing page answers at.
func canonicalAddress(held content.Address) string {
	listing := held.Item.Path
	if held.Kind == content.KindArchive {
		listing = held.Type.RouteWord
	}
	if held.Page > 1 {
		return numberedPage(listing, held.Page)
	}
	return "/" + listing
}

// sameListing reports whether both addresses hold the same item or the same page of the same listing.
func sameListing(a, b content.Address) bool {
	return a.Kind == b.Kind && a.Type.Key == b.Type.Key && a.Item.ID == b.Item.ID && a.Page == b.Page
}

// CanonicalRedirect returns a handler that sends a listing page named
// another way to the one address it answers at before next serves it,
// and serves every other request through next unchanged.
func CanonicalRedirect(cfg Config, next http.Handler) http.Handler {
	checker := &site{addresses: content.NewResolver(cfg.Content, cfg.Types)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if target := checker.listingRedirectTarget(r); target != "" {
			if cfg.BeforeRedirect != nil {
				cfg.BeforeRedirect(w, r)
			}
			serveRedirect(w, r, target)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// listingRedirectTarget returns the one address a listing page named
// another way answers at, empty when the request stays as it came.
func (s *site) listingRedirectTarget(r *http.Request) string {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return ""
	}
	if !nonCanonicalListingAddress(r.URL.Path) {
		return "" // plain address or theme file: no lookup at all
	}
	held, err := s.addresses.Resolve(r.Context(), r.URL.Path)
	if err != nil {
		return "" // includes ErrNotFound: the theme answers as before
	}
	if held.Kind != content.KindArchive && held.Kind != content.KindTerm {
		return "" // listings only; item addresses are the built-in rule's other half
	}
	return s.redirectTarget(r, held)
}

// nonCanonicalListingAddress reports whether path could name a listing
// page another way: a trailing slash, an empty segment, or a trailing
// page/<number> that is page 1 or is not written as a plain number.
func nonCanonicalListingAddress(path string) bool {
	if path != "/" && strings.HasSuffix(path, "/") {
		return true
	}
	if strings.Contains(path, "//") {
		return true
	}
	return firstOrPaddedPageAddress(strings.Split(strings.Trim(path, "/"), "/"))
}

// firstOrPaddedPageAddress reports whether the last two segments name
// page 1 or a zero padded page number, the two spellings of a listing
// address that always belong to another address.
func firstOrPaddedPageAddress(segments []string) bool {
	if len(segments) < 2 {
		return false
	}
	word, last := segments[len(segments)-2], segments[len(segments)-1]
	if word != content.PageWord {
		return false
	}
	page, err := strconv.Atoi(last)
	if err != nil || page < 1 {
		return false
	}
	return page == 1 || last != strconv.Itoa(page)
}

// serveRedirect answers with a permanent redirect to the address and the request's query, with no body.
func serveRedirect(w http.ResponseWriter, r *http.Request, address string) {
	target := url.URL{Path: address, RawQuery: r.URL.RawQuery}
	w.Header()["Content-Type"] = nil
	http.Redirect(w, r, target.String(), http.StatusMovedPermanently)
}

// serveTerm renders a term page, the item itself above what points at it.
func (s *site) serveTerm(w http.ResponseWriter, r *http.Request, held content.Address) {
	perPage := s.pageSize(r.Context())
	rows, total, err := s.posts.RelatedTo(r.Context(), held.Item.ID, held.Page, perPage)
	if err != nil {
		serveError(w)
		return
	}
	page := sdk.PageMeta{Kind: sdk.PageTerm, Type: held.Item.Type, Page: held.Page}
	shell := s.shell(r, s.titleOf(held.Item.Title), page, &held.Item)
	summaries := make([]summary, len(rows))
	for i, p := range rows {
		summaries[i] = newSummary(p, shell.T)
	}
	s.render(w, termTemplate, http.StatusOK, termData{
		Shell: shell,
		Post:  newDetail(held.Item, shell.T),
		Posts: summaries,
		Older: olderLink(held.Item.Path, held.Page, total, perPage),
		Newer: newerLink(held.Item.Path, held.Page),
	})
}

// serveList renders one page of the published content of a type.
func (s *site) serveList(w http.ResponseWriter, r *http.Request, listed content.Type, page int) {
	perPage := s.pageSize(r.Context())
	rows, total, err := s.posts.List(r.Context(), content.Filter{
		Type:     listed.Key,
		Statuses: []content.Status{content.StatusPublished},
		OrderBy:  content.OrderByDate,
		Order:    content.OrderDesc,
		Page:     page,
		PerPage:  perPage,
	})
	if err != nil {
		serveError(w)
		return
	}
	shell := s.shell(r, s.listingTitle(listed), sdk.PageMeta{Kind: sdk.PageArchive, Type: listed.Key, Page: page}, nil)
	summaries := make([]summary, len(rows))
	for i, p := range rows {
		summaries[i] = newSummary(p.Content, shell.T)
	}
	s.render(w, indexTemplate, http.StatusOK, listData{
		Shell: shell,
		Posts: summaries,
		Older: olderLink(listed.RouteWord, page, total, perPage),
		Newer: newerLink(listed.RouteWord, page),
	})
}

// listingTitle returns the document title a listing carries.
func (s *site) listingTitle(listed content.Type) string {
	if listed.RouteWord == "" {
		return s.titleOf("")
	}
	return s.titleOf(listed.PluralLabel)
}

// titleOf returns the document title of a page about part, the site's name alone when part is empty.
func (s *site) titleOf(part string) string {
	if part == "" {
		return s.title
	}
	return part + " | " + s.title
}

// serveItem renders one published content item.
func (s *site) serveItem(w http.ResponseWriter, r *http.Request, held content.Content) {
	shell := s.shell(r, s.titleOf(held.Title), sdk.PageMeta{Kind: sdk.PageItem, Type: held.Type}, &held)
	s.render(w, postTemplate, http.StatusOK, detailData{Shell: shell, Post: newDetail(held, shell.T)})
}

// serveNotFound renders the page reporting that nothing lives at an address.
func (s *site) serveNotFound(w http.ResponseWriter, r *http.Request) {
	shell := s.shell(r, "", sdk.PageMeta{Kind: sdk.PageNotFound}, nil)
	shell.Title = s.titleOf(shell.T.Get(notFoundTitle))
	s.render(w, notFoundTemplate, http.StatusNotFound, listData{Shell: shell})
}

// serveError reports that the site could not be rendered.
func serveError(w http.ResponseWriter) {
	http.Error(w, "the site is unavailable", http.StatusInternalServerError)
}

// pageSize returns how many summaries a listing carries, as the site chose or by default.
func (s *site) pageSize(ctx context.Context) int {
	if s.locale == nil {
		return content.DefaultPerPage
	}
	held, found, err := s.locale.Lookup(ctx, content.PerPageSettingKey)
	if err != nil {
		return content.DefaultPerPage
	}
	return content.ResolvePerPage(held, found)
}

// language returns the language the site chose for itself, en-US when it chose none.
func (s *site) language(ctx context.Context) string {
	if s.locale == nil {
		return i18n.DefaultLocale
	}
	held, found, err := s.locale.Lookup(ctx, content.LocaleSettingKey)
	if err != nil || !found || held == "" {
		return i18n.DefaultLocale
	}
	return held
}

// shell returns the chrome a page carries under the given document title, with the tags plugins add to its head.
func (s *site) shell(r *http.Request, title string, page sdk.PageMeta, shown *content.Content) Shell {
	locale := s.language(r.Context())
	return Shell{
		SiteTitle: s.title,
		Title:     title,
		Generator: s.generator,
		Lang:      locale,
		T:         i18n.For(locale),
		Head:      s.headOf(r, page, shown),
	}
}

// headOf returns the tags plugins add to the head of the page showing the content shown, written as HTML.
func (s *site) headOf(r *http.Request, page sdk.PageMeta, shown *content.Content) template.HTML {
	if s.head == nil || !s.head.Heads() {
		return ""
	}
	page.Path, page.SiteTitle = r.URL.Path, s.title
	if shown != nil {
		page.Item = itemOf(*shown)
	}
	return headtag.Write(s.head.HeadTags(r.Context(), page))
}

// itemOf returns the item a plugin sees of the content a page shows, its body and fields left out.
func itemOf(c content.Content) *sdk.Item {
	published := c.UpdatedAt
	if c.PublishedAt != nil {
		published = *c.PublishedAt
	}
	return &sdk.Item{
		ID: sdk.ID(c.ID), Type: c.Type, Path: c.Path, Slug: c.Slug, Title: c.Title, Excerpt: c.Excerpt,
		PublishedAt: published, UpdatedAt: c.UpdatedAt,
	}
}

// render writes the executed template, leaving a failed render an error rather than a partial page.
func (s *site) render(w http.ResponseWriter, tmpl *template.Template, status int, data any) {
	var page bytes.Buffer
	if err := tmpl.ExecuteTemplate(&page, "shell", data); err != nil {
		serveError(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = page.WriteTo(w)
}

// newSummary returns the listing view of a published content.
func newSummary(p content.Content, t *i18n.Translator) summary {
	at := publishedAt(p)
	return summary{
		Title:    p.Title,
		URL:      "/" + p.Path,
		Excerpt:  p.Excerpt,
		DateText: t.Date(at),
		DateAttr: at.Format(dateAttr),
	}
}

// newDetail returns the page view of a published content.
func newDetail(p content.Content, t *i18n.Translator) detail {
	at := publishedAt(p)
	return detail{
		Title:    p.Title,
		DateText: t.Date(at),
		DateAttr: at.Format(dateAttr),
		Content:  publichtml.Render(p.Content),
	}
}

// publishedAt returns when the post went public, in UTC.
func publishedAt(p content.Content) time.Time {
	if p.PublishedAt != nil {
		return p.PublishedAt.UTC()
	}
	return p.UpdatedAt.UTC()
}

// olderLink returns the address of the page after this one, empty at the last.
func olderLink(routeWord string, page, total, perPage int) string {
	if page >= (total+perPage-1)/perPage {
		return ""
	}
	return numberedPage(routeWord, page+1)
}

// newerLink returns the address of the page before this one, empty at the first.
func newerLink(routeWord string, page int) string {
	if page <= 1 {
		return ""
	}
	if page == 2 {
		return "/" + routeWord
	}
	return numberedPage(routeWord, page-1)
}

// numberedPage returns the address a numbered listing page answers at.
func numberedPage(routeWord string, page int) string {
	return "/" + content.AddressUnder(routeWord, content.PageWord+"/"+strconv.Itoa(page))
}
