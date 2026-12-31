// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gopherium/gouncer"
	"github.com/gopherium/gouncer/authkit/testkit"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/server"
)

var _ content.Store = (*fakePostStore)(nil)

// fakePostStore is an in-memory post store double with per-method error injection.
type fakePostStore struct {
	posts        map[uuid.UUID]content.Content
	authors      map[uuid.UUID]string
	lastFilter   content.Filter
	createErr    error
	byIDErr      error
	publishedErr error
	listErr      error
	updateErr    error
	trashErr     error
	restoreErr   error
	deleteErr    error
	emptyErr     error
	authoredErr  error
	childrenErr  error
	depthErr     error
	targetsErr   error
	relatedErr   error
	pointingErr  error
	pointingLeft int
	declared     *fakeTypeStore
	byIDErrFor   map[uuid.UUID]error

	revisions         []content.Revision
	revisionsErr      error
	revisionErr       error
	deleteRevisionErr error
	saveAutosaveErr   error
	autosaveErr       error
	deleteAutosaveErr error
	lastSnapshot      *content.Revision
	lastRevisionCap   int
}

// Depth returns how many levels of content nest below the item.
func (s *fakePostStore) Depth(ctx context.Context, id uuid.UUID) (int, error) {
	if s.depthErr != nil {
		return 0, s.depthErr
	}
	below := 0
	for _, stored := range s.posts {
		if stored.ParentID == nil || *stored.ParentID != id {
			continue
		}
		under, err := s.Depth(ctx, stored.ID)
		if err != nil {
			return 0, err
		}
		below = max(below, under+1)
	}
	return below, nil
}

// Children returns how many items nest under the item.
func (s *fakePostStore) Children(_ context.Context, id uuid.UUID) (int, error) {
	if s.childrenErr != nil {
		return 0, s.childrenErr
	}
	held := 0
	for _, stored := range s.posts {
		if stored.ParentID != nil && *stored.ParentID == id {
			held++
		}
	}
	return held, nil
}

// PublishedByPath returns the published item at the address, or [content.ErrNotFound].
func (s *fakePostStore) PublishedByPath(_ context.Context, path string) (content.Content, error) {
	if s.publishedErr != nil {
		return content.Content{}, s.publishedErr
	}
	for _, stored := range s.posts {
		if stored.Path == path && stored.Status == content.StatusPublished {
			return stored, nil
		}
	}
	return content.Content{}, content.ErrNotFound
}

// newFakePostStore returns an empty in-memory post store double.
func newFakePostStore() *fakePostStore {
	return &fakePostStore{posts: map[uuid.UUID]content.Content{}}
}

// add stores p directly.
func (s *fakePostStore) add(p content.Content) content.Content {
	s.posts[p.ID] = p
	return p
}

// ordered returns the stored posts newest first.
func (s *fakePostStore) ordered() []content.Content {
	posts := make([]content.Content, 0, len(s.posts))
	for _, p := range s.posts {
		posts = append(posts, p)
	}
	slices.SortFunc(posts, func(a, b content.Content) int {
		return strings.Compare(b.ID.String(), a.ID.String())
	})
	return posts
}

// Create stores p unless a create error is injected.
func (s *fakePostStore) Create(_ context.Context, p content.Content) (content.Content, error) {
	if s.createErr != nil {
		return content.Content{}, s.createErr
	}
	return s.add(p), nil
}

// ByID returns the stored post, or [content.ErrNotFound].
func (s *fakePostStore) ByID(_ context.Context, id uuid.UUID) (content.Content, error) {
	if held, found := s.byIDErrFor[id]; found {
		return content.Content{}, held
	}
	if s.byIDErr != nil {
		return content.Content{}, s.byIDErr
	}
	p, ok := s.posts[id]
	if !ok {
		return content.Content{}, content.ErrNotFound
	}
	return p, nil
}

// List returns the stored posts matching the filter's statuses and search.
func (s *fakePostStore) List(_ context.Context, f content.Filter) ([]content.ListedItem, int, error) {
	s.lastFilter = f
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	matchingPosts := make([]content.ListedItem, 0, len(s.posts))
	for _, p := range s.ordered() {
		if p.Type != f.Type {
			continue
		}
		if !slices.Contains(statusesOf(f), p.Status) {
			continue
		}
		if f.Search != "" && !strings.Contains(strings.ToLower(p.Title), strings.ToLower(f.Search)) {
			continue
		}
		p.Content = ""
		matchingPosts = append(matchingPosts, content.ListedItem{
			Content: p, AuthorName: s.authors[p.AuthorID], ParentTitle: s.parentTitle(p),
		})
	}
	total := len(matchingPosts)
	start := min((f.Page-1)*f.PerPage, total)
	return matchingPosts[start:min(start+f.PerPage, total)], total, nil
}

// statusesOf returns the statuses the filter names, or every one a listing holds when it names none.
func statusesOf(f content.Filter) []content.Status {
	if len(f.Statuses) == 0 {
		return content.ListedStatuses()
	}
	return f.Statuses
}

// parentTitle returns the title of the stored post's parent, empty at the top level.
func (s *fakePostStore) parentTitle(p content.Content) string {
	if p.ParentID == nil {
		return ""
	}
	return s.posts[*p.ParentID].Title
}

// RelatedTo returns the published items pointing at the target, newest first, and the total.
func (s *fakePostStore) RelatedTo(
	_ context.Context, target uuid.UUID, page, perPage int,
) ([]content.Content, int, error) {
	if s.relatedErr != nil {
		return nil, 0, s.relatedErr
	}
	matched := make([]content.Content, 0, len(s.posts))
	for _, p := range s.ordered() {
		if p.Status != content.StatusPublished || !pointsAt(p.Fields, target) {
			continue
		}
		p.Content = ""
		matched = append(matched, p)
	}
	total := len(matched)
	start := min((page-1)*perPage, total)
	return matched[start:min(start+perPage, total)], total, nil
}

// Update stores the post's fields and any snapshot unless an update error is injected.
func (s *fakePostStore) Update(
	_ context.Context, p content.Content, expectedUpdatedAt time.Time, snapshot *content.Revision, revisionCap int,
) (content.Content, error) {
	if s.updateErr != nil {
		return content.Content{}, s.updateErr
	}
	existing, ok := s.posts[p.ID]
	if !ok {
		return content.Content{}, content.ErrNotFound
	}
	if !existing.UpdatedAt.Equal(expectedUpdatedAt) {
		return content.Content{}, content.ErrConflict
	}
	s.lastSnapshot, s.lastRevisionCap = snapshot, revisionCap
	if snapshot != nil {
		s.revisions = append(s.revisions, *snapshot)
	}
	return s.add(p), nil
}

// Trash marks the stored post trashed.
func (s *fakePostStore) Trash(_ context.Context, id uuid.UUID, updatedAt time.Time) (content.Content, error) {
	if s.trashErr != nil {
		return content.Content{}, s.trashErr
	}
	p, ok := s.posts[id]
	if !ok {
		return content.Content{}, content.ErrNotFound
	}
	p.Status = content.StatusTrash
	p.Slug += "-trashed-abcd1234"
	p.UpdatedAt = updatedAt
	return s.add(p), nil
}

// Restore returns the stored post to draft.
func (s *fakePostStore) Restore(_ context.Context, id uuid.UUID, updatedAt time.Time) (content.Content, error) {
	if s.restoreErr != nil {
		return content.Content{}, s.restoreErr
	}
	p, ok := s.posts[id]
	if !ok {
		return content.Content{}, content.ErrNotFound
	}
	p.Status = content.StatusDraft
	p.Slug = strings.TrimSuffix(p.Slug, "-trashed-abcd1234")
	p.UpdatedAt = updatedAt
	return s.add(p), nil
}

// Delete removes the stored content.
func (s *fakePostStore) Delete(_ context.Context, id uuid.UUID) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if _, ok := s.posts[id]; !ok {
		return content.ErrNotFound
	}
	delete(s.posts, id)
	return nil
}

// EmptyTrash removes the trashed posts of the type, only the author's when one is named, counting what it left.
func (s *fakePostStore) EmptyTrash(_ context.Context, typeKey string, author *uuid.UUID) (int, int, error) {
	if s.emptyErr != nil {
		return 0, 0, s.emptyErr
	}
	deleted, kept := 0, 0
	for id, p := range s.posts {
		if p.Type != typeKey || p.Status != content.StatusTrash {
			continue
		}
		if author != nil && p.AuthorID != *author {
			kept++
			continue
		}
		delete(s.posts, id)
		deleted++
	}
	return deleted, kept, nil
}

// DeleteAutoDrafts removes the auto-drafts created before the given time and returns how many.
func (s *fakePostStore) DeleteAutoDrafts(_ context.Context, createdBefore time.Time) (int, error) {
	deleted := 0
	for id, p := range s.posts {
		if p.Status == content.StatusAutoDraft && p.CreatedAt.Before(createdBefore) {
			delete(s.posts, id)
			deleted++
		}
	}
	return deleted, nil
}

// Revisions returns the post's stored revisions newest first, without content.
func (s *fakePostStore) Revisions(_ context.Context, postID uuid.UUID) ([]content.Revision, error) {
	if s.revisionsErr != nil {
		return nil, s.revisionsErr
	}
	stored := make([]content.Revision, 0, len(s.revisions))
	for _, r := range s.revisions {
		if r.ContentID != postID {
			continue
		}
		r.Content = ""
		stored = append(stored, r)
	}
	slices.SortFunc(stored, func(a, b content.Revision) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	return stored, nil
}

// RevisionByID returns the stored revision, or [content.ErrRevisionNotFound].
func (s *fakePostStore) RevisionByID(_ context.Context, postID, revisionID uuid.UUID) (content.Revision, error) {
	if s.revisionErr != nil {
		return content.Revision{}, s.revisionErr
	}
	for _, r := range s.revisions {
		if r.ID == revisionID && r.ContentID == postID {
			return r, nil
		}
	}
	return content.Revision{}, content.ErrRevisionNotFound
}

// DeleteRevision removes the stored revision, or reports [content.ErrRevisionNotFound].
func (s *fakePostStore) DeleteRevision(_ context.Context, postID, revisionID uuid.UUID) error {
	if s.deleteRevisionErr != nil {
		return s.deleteRevisionErr
	}
	for i, r := range s.revisions {
		if r.ID == revisionID && r.ContentID == postID {
			s.revisions = append(s.revisions[:i], s.revisions[i+1:]...)
			return nil
		}
	}
	return content.ErrRevisionNotFound
}

// SaveAutosave stores the author's autosave, replacing any earlier one, and makes an auto-draft a draft.
func (s *fakePostStore) SaveAutosave(_ context.Context, autosave content.Revision) (content.Revision, error) {
	if s.saveAutosaveErr != nil {
		return content.Revision{}, s.saveAutosaveErr
	}
	if p := s.posts[autosave.ContentID]; p.Status == content.StatusAutoDraft {
		p.Status = content.StatusDraft
		s.posts[p.ID] = p
	}
	for i, r := range s.revisions {
		if r.Kind == content.RevisionKindAutosave && r.ContentID == autosave.ContentID && r.AuthorID == autosave.AuthorID {
			autosave.ID = r.ID
			s.revisions[i] = autosave
			return autosave, nil
		}
	}
	s.revisions = append(s.revisions, autosave)
	return autosave, nil
}

// DeleteAutosave removes the author's autosave of the content.
func (s *fakePostStore) DeleteAutosave(_ context.Context, postID, authorID uuid.UUID) error {
	if s.deleteAutosaveErr != nil {
		return s.deleteAutosaveErr
	}
	for i, r := range s.revisions {
		if r.Kind == content.RevisionKindAutosave && r.ContentID == postID && r.AuthorID == authorID {
			s.revisions = append(s.revisions[:i], s.revisions[i+1:]...)
			return nil
		}
	}
	return nil
}

// Autosave returns the author's autosave, or [content.ErrRevisionNotFound].
func (s *fakePostStore) Autosave(_ context.Context, postID, authorID uuid.UUID) (content.Revision, error) {
	if s.autosaveErr != nil {
		return content.Revision{}, s.autosaveErr
	}
	for _, r := range s.revisions {
		if r.Kind == content.RevisionKindAutosave && r.ContentID == postID && r.AuthorID == authorID {
			return r, nil
		}
	}
	return content.Revision{}, content.ErrRevisionNotFound
}

// CountsByAuthor returns how many published and private posts of the type each author wrote.
func (s *fakePostStore) CountsByAuthor(_ context.Context, typeKey string) (map[uuid.UUID]int, error) {
	if s.authoredErr != nil {
		return nil, s.authoredErr
	}
	counts := map[uuid.UUID]int{}
	for _, p := range s.posts {
		if p.Type == typeKey && (p.Status == content.StatusPublished || p.Status == content.StatusPrivate) {
			counts[p.AuthorID]++
		}
	}
	return counts, nil
}

// versionedBody returns a write request body carrying the version and the given fields.
func versionedBody(t *testing.T, version time.Time, fields map[string]any) string {
	t.Helper()
	body := map[string]any{"updated_at": version}
	maps.Copy(body, fields)
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("Marshal(%v) error = %v, want nil", body, err)
	}
	return string(encoded)
}

// newPost returns a draft post authored by author.
func newPost(t *testing.T, title string, author uuid.UUID) content.Content {
	t.Helper()
	p, err := content.New(postType(), nil, title, author)
	if err != nil {
		t.Fatalf("New(%q) error = %v, want nil", title, err)
	}
	return p
}

// authedPostServer returns a handler that carries a session, the post store behind it, and the signed-in user.
func authedPostServer(t *testing.T) (http.Handler, *fakePostStore, gouncer.User) {
	t.Helper()
	users := newFakeUserStore()
	ada := addAda(t, users)
	posts := newFakePostStore()
	posts.authors = map[uuid.UUID]string{ada.ID: ada.Name}
	handler := server.NewServer(serverConfig(users, posts))
	cookie := loginCookie(t, handler)
	authed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(cookie)
		handler.ServeHTTP(w, r)
	})
	return authed, posts, ada
}

// typedPostServer returns a signed in handler, the post store, the type store behind it, and the signed-in user.
func typedPostServer(t *testing.T) (http.Handler, *fakePostStore, *fakeTypeStore, gouncer.User) {
	t.Helper()
	users := newFakeUserStore()
	ada := addAda(t, users)
	posts := newFakePostStore()
	types := newFakeTypeStore()
	handler := server.NewServer(server.Config{Users: users, Content: posts, Types: types})
	cookie := loginCookie(t, handler)
	authed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(cookie)
		handler.ServeHTTP(w, r)
	})
	return authed, posts, types, ada
}

// serverConfig returns a server config over the given stores.
func serverConfig(users server.UserStore, posts content.Store) server.Config {
	return server.Config{Users: users, Content: posts, Types: newFakeTypeStore()}
}

// postType returns the built-in post type as the registry holds it.
func postType() content.Type {
	return content.Type{
		Key: content.TypePost, SingularLabel: "Post", PluralLabel: "Posts",
		Revisions: true, RevisionCap: 100, PageKind: content.PageKindSingle,
		Default: true, Active: true, Description: "Manage the posts on this site.",
	}
}

// errRegistryDown stands for a registry the database cannot answer for.
var errRegistryDown = errors.New("the registry is unreachable")

// fakeTypeStore holds the content type registry in memory.
type fakeTypeStore struct {
	mu          sync.Mutex
	types       []content.Type
	nested      map[string]int
	groups      []content.Group
	nextGroupID int
	nextFieldID int
	listErr     error
	subErr      error
	updateErr   error
}

// newFakeTypeStore returns a registry holding the built-in post type.
func newFakeTypeStore() *fakeTypeStore {
	return &fakeTypeStore{types: []content.Type{postType()}}
}

// register stores a type directly.
func (s *fakeTypeStore) register(t content.Type) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.types = append(s.types, t)
}

// List returns every stored type in registration order, refusing an ended context.
func (s *fakeTypeStore) List(ctx context.Context) ([]content.Type, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	stored := make([]content.Type, len(s.types))
	copy(stored, s.types)
	for i, held := range stored {
		stored[i].Fields = s.flattened(held.Key, held.Fields)
	}
	return stored, nil
}

// fakeParams holds the rule sources the fake store evaluates locations with.
var fakeParams = content.DefaultParamRegistry(nil)

// flattened returns the type's own fields beside those its matching groups place on it.
func (s *fakeTypeStore) flattened(typeKey string, own []content.Field) []content.Field {
	fields := append([]content.Field(nil), own...)
	served := make(map[string]bool, len(fields))
	for _, f := range fields {
		served[f.Key] = true
	}
	screen := content.Screen{content.ScreenContentType: typeKey}
	for _, g := range s.groups {
		if !g.Active || !g.Location.Match(screen, fakeParams) {
			continue
		}
		for _, f := range g.Fields {
			if served[f.Key] {
				continue
			}
			served[f.Key] = true
			f.TypeKey = typeKey
			fields = append(fields, f)
		}
	}
	return fields
}

// CreateGroup stores a new field group at the end of the order, stamped now.
func (s *fakeTypeStore) CreateGroup(_ context.Context, g content.Group) (content.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextGroupID++
	g.ID, g.Active, g.Position = s.nextGroupID+len(s.types), true, len(s.groups)+1
	g.CreatedAt = time.Now().UTC()
	g.UpdatedAt = g.CreatedAt
	if g.Key == "" {
		g.Key = s.freeGroupKey(content.GroupKeyFrom(g.Title))
	}
	s.groups = append(s.groups, g)
	return g, nil
}

// freeGroupKey returns the stem, numbered upward until no stored group carries it.
func (s *fakeTypeStore) freeGroupKey(stem string) string {
	taken := make(map[string]bool, len(s.groups))
	for _, held := range s.groups {
		taken[held.Key] = true
	}
	key := stem
	for n := 2; taken[key]; n++ {
		key = fmt.Sprintf("%s-%d", stem, n)
	}
	return key
}

// UpdateGroup stores the group's title, location and resting flag with the fields it points anew, stamped now.
func (s *fakeTypeStore) UpdateGroup(
	_ context.Context, g content.Group, repointed []content.Field, _ content.Recheck,
) (content.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, held := range s.groups {
		if held.ID != g.ID {
			continue
		}
		held.Title, held.Location, held.Active, held.UpdatedAt = g.Title, g.Location, g.Active, time.Now().UTC()
		for _, f := range repointed {
			at := slices.IndexFunc(held.Fields, func(stored content.Field) bool { return stored.Key == f.Key })
			if at >= 0 {
				held.Fields[at] = f
			}
		}
		s.groups[i] = held
		return held, nil
	}
	return content.Group{}, content.ErrGroupNotFound
}

// DeleteGroup removes the group and every field it holds.
func (s *fakeTypeStore) DeleteGroup(_ context.Context, id int, _ content.Recheck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, held := range s.groups {
		if held.ID == id {
			s.groups = append(s.groups[:i], s.groups[i+1:]...)
			return nil
		}
	}
	return content.ErrGroupNotFound
}

// ReorderGroups stores the given order on the groups.
func (s *fakeTypeStore) ReorderGroups(_ context.Context, ids []int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ordered := make([]content.Group, 0, len(ids))
	for _, id := range ids {
		for _, held := range s.groups {
			if held.ID == id {
				ordered = append(ordered, held)
			}
		}
	}
	s.groups = ordered
	return nil
}

// CreateFieldInGroup declares the field inside the group.
func (s *fakeTypeStore) CreateFieldInGroup(
	_ context.Context, groupID int, f content.Field, _ content.Recheck,
) (content.Field, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, held := range s.groups {
		if held.ID != groupID {
			continue
		}
		s.nextFieldID++
		f.ID, f.GroupID = s.nextFieldID, groupID
		s.groups[i].Fields = append(held.Fields, f)
		return f, nil
	}
	return content.Field{}, content.ErrGroupNotFound
}

// CreateSubField declares the field inside the container the parent names.
func (s *fakeTypeStore) CreateSubField(
	_ context.Context, parentID int, f content.Field, _ int,
) (content.Field, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subErr != nil {
		return content.Field{}, s.subErr
	}
	s.nextFieldID++
	f.ID, f.ParentID = s.nextFieldID, parentID
	for i, held := range s.groups {
		grown, found := fieldGrown(held.Fields, parentID, f)
		if !found {
			continue
		}
		f.GroupID = held.ID
		s.groups[i].Fields = grown
		return f, nil
	}
	return content.Field{}, content.ErrFieldNotFound
}

// DeleteSubField removes the field standing inside a container.
func (s *fakeTypeStore) DeleteSubField(_ context.Context, id int, _ content.Recheck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subErr != nil {
		return s.subErr
	}
	for i, held := range s.groups {
		pruned, found := fieldPruned(held.Fields, id)
		if !found {
			continue
		}
		s.groups[i].Fields = pruned
		return nil
	}
	return content.ErrFieldNotFound
}

// fieldGrown returns the declared fields with the new one placed inside the parent it names.
func fieldGrown(declared []content.Field, parentID int, f content.Field) ([]content.Field, bool) {
	grown := make([]content.Field, len(declared))
	copy(grown, declared)
	for i, held := range grown {
		if held.ID == parentID {
			grown[i].Fields = append(append([]content.Field{}, held.Fields...), f)
			return grown, true
		}
		if inside, found := fieldGrown(held.Fields, parentID, f); found {
			grown[i].Fields = inside
			return grown, true
		}
	}
	return declared, false
}

// fieldPruned returns the declared fields without the one the identity names.
func fieldPruned(declared []content.Field, id int) ([]content.Field, bool) {
	for i, held := range declared {
		if held.ID == id {
			return append(append([]content.Field{}, declared[:i]...), declared[i+1:]...), true
		}
		if inside, found := fieldPruned(held.Fields, id); found {
			pruned := make([]content.Field, len(declared))
			copy(pruned, declared)
			pruned[i].Fields = inside
			return pruned, true
		}
	}
	return declared, false
}

// UpdateSubField stores the edit onto the field standing inside a container.
func (s *fakeTypeStore) UpdateSubField(
	_ context.Context, id int, f content.Field, _ time.Time,
) (content.Field, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subErr != nil {
		return content.Field{}, s.subErr
	}
	for i, held := range s.groups {
		edited, stored, found := fieldEdited(held.Fields, id, f)
		if !found {
			continue
		}
		s.groups[i].Fields = edited
		return stored, nil
	}
	return content.Field{}, content.ErrFieldNotFound
}

// fieldEdited returns the declared fields with the edit carried onto the one the identity names.
func fieldEdited(
	declared []content.Field, id int, f content.Field,
) ([]content.Field, content.Field, bool) {
	edited := make([]content.Field, len(declared))
	copy(edited, declared)
	for i, held := range edited {
		if held.ID == id {
			held.Label, held.Required, held.Settings = f.Label, f.Required, f.Settings
			held.UpdatedAt = f.UpdatedAt
			edited[i] = held
			return edited, held, true
		}
		if inside, stored, found := fieldEdited(held.Fields, id, f); found {
			edited[i].Fields = inside
			return edited, stored, true
		}
	}
	return declared, content.Field{}, false
}

// ReorderSubFields stands the fields inside the container in the order the keys name.
func (s *fakeTypeStore) ReorderSubFields(_ context.Context, parentID int, keys []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subErr != nil {
		return s.subErr
	}
	for i, held := range s.groups {
		stood, found := fieldsStood(held.Fields, parentID, keys)
		if !found {
			continue
		}
		s.groups[i].Fields = stood
		return nil
	}
	return content.ErrFieldNotFound
}

// fieldsStood returns the declared fields with the container's own fields in the order the keys name.
func fieldsStood(declared []content.Field, parentID int, keys []string) ([]content.Field, bool) {
	stood := make([]content.Field, len(declared))
	copy(stood, declared)
	for i, held := range stood {
		if held.ID == parentID {
			stood[i].Fields = fieldsInOrder(held.Fields, keys)
			return stood, true
		}
		if inside, found := fieldsStood(held.Fields, parentID, keys); found {
			stood[i].Fields = inside
			return stood, true
		}
	}
	return declared, false
}

// fieldsInOrder returns the fields standing in the order the keys name.
func fieldsInOrder(declared []content.Field, keys []string) []content.Field {
	stood := make([]content.Field, 0, len(declared))
	for _, key := range keys {
		for _, held := range declared {
			if held.Key == key {
				stood = append(stood, held)
			}
		}
	}
	return stood
}

// UpdateFieldInGroup stores the field's label, required flag and settings inside its group.
func (s *fakeTypeStore) UpdateFieldInGroup(
	_ context.Context, groupID int, f content.Field, _ time.Time, _ content.Recheck,
) (content.Field, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, held := range s.groups {
		if held.ID != groupID {
			continue
		}
		for j, stored := range held.Fields {
			if stored.Key == f.Key {
				s.groups[i].Fields[j] = f
				return f, nil
			}
		}
	}
	return content.Field{}, content.ErrFieldNotFound
}

// DeleteFieldInGroup removes the field from its group.
func (s *fakeTypeStore) DeleteFieldInGroup(_ context.Context, groupID int, key string, _ content.Recheck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, held := range s.groups {
		if held.ID != groupID {
			continue
		}
		for j, stored := range held.Fields {
			if stored.Key == key {
				s.groups[i].Fields = append(held.Fields[:j], held.Fields[j+1:]...)
				return nil
			}
		}
	}
	return content.ErrFieldNotFound
}

// DeleteFieldsOfGroup removes every named field from its group.
func (s *fakeTypeStore) DeleteFieldsOfGroup(
	ctx context.Context, groupID int, keys []string, _ content.Recheck,
) error {
	for _, key := range keys {
		if err := s.DeleteFieldInGroup(ctx, groupID, key, nil); err != nil {
			return err
		}
	}
	return nil
}

// ReorderFieldsInGroup stores the given order on the group's fields.
func (s *fakeTypeStore) ReorderFieldsInGroup(_ context.Context, groupID int, keys []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, held := range s.groups {
		if held.ID != groupID {
			continue
		}
		ordered := make([]content.Field, 0, len(keys))
		for _, key := range keys {
			for _, stored := range held.Fields {
				if stored.Key == key {
					ordered = append(ordered, stored)
				}
			}
		}
		s.groups[i].Fields = ordered
		return nil
	}
	return content.ErrGroupNotFound
}

// MoveField carries the field to the top of the group, or inside the container the parent names.
func (s *fakeTypeStore) MoveField(
	_ context.Context, id, toGroup, toParent, _ int, _ content.Recheck,
) (content.Field, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var carried content.Field
	found := false
	for i := range s.groups {
		if s.groups[i].Fields, carried, found = carriedOut(s.groups[i].Fields, id); found {
			break
		}
	}
	if !found {
		return content.Field{}, content.ErrFieldNotFound
	}
	carried.GroupID, carried.ParentID = toGroup, toParent
	for i, held := range s.groups {
		if held.ID != toGroup {
			continue
		}
		if toParent == 0 {
			s.groups[i].Fields = append(held.Fields, carried)
			return carried, nil
		}
		grown, found := fieldGrown(held.Fields, toParent, carried)
		if !found {
			return content.Field{}, content.ErrFieldNotFound
		}
		s.groups[i].Fields = grown
		return carried, nil
	}
	return content.Field{}, content.ErrGroupNotFound
}

// carriedOut returns the fields without the one carrying the identity, and that field, however deep it stood.
func carriedOut(fields []content.Field, id int) ([]content.Field, content.Field, bool) {
	for i := range fields {
		if fields[i].ID == id {
			return append(fields[:i:i], fields[i+1:]...), fields[i], true
		}
		if inside, held, found := carriedOut(fields[i].Fields, id); found {
			fields[i].Fields = inside
			return fields, held, true
		}
	}
	return fields, content.Field{}, false
}

// ListGroups returns the stored groups beside one per type holding the fields it declares.
func (s *fakeTypeStore) ListGroups(context.Context) ([]content.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	groups := make([]content.Group, 0, len(s.types)+len(s.groups))
	for i, t := range s.types {
		if len(t.Fields) == 0 {
			continue
		}
		groups = append(groups, content.Group{
			ID: i + 1, Title: t.SingularLabel + " fields", Active: true, Fields: t.Fields,
		})
	}
	return append(groups, s.groups...), nil
}

// ByKey returns the stored type carrying the key.
func (s *fakeTypeStore) ByKey(_ context.Context, key string) (content.Type, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.types {
		if t.Key == key {
			return t, nil
		}
	}
	return content.Type{}, content.ErrTypeNotFound
}

// Create stores a new type.
func (s *fakeTypeStore) Create(_ context.Context, t content.Type) (content.Type, error) {
	s.register(t)
	return t, nil
}

// Update stores the edited type, keeping it nesting while the test says its items nest.
func (s *fakeTypeStore) Update(_ context.Context, t content.Type) (content.Type, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.updateErr != nil {
		return content.Type{}, s.updateErr
	}
	for i, stored := range s.types {
		if stored.Key != t.Key {
			continue
		}
		if stored.Hierarchical && !t.Hierarchical && s.nested[t.Key] > 0 {
			return content.Type{}, content.NestingInUse(t.Key, s.nested[t.Key])
		}
		s.types[i] = t
		return t, nil
	}
	return content.Type{}, content.ErrTypeNotFound
}

// Nested returns how many items the test says sit inside another under the type.
func (s *fakeTypeStore) Nested(_ context.Context, key string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nested[key], nil
}

// Delete removes the type carrying the key.
func (s *fakeTypeStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, stored := range s.types {
		if stored.Key == key {
			s.types = append(s.types[:i], s.types[i+1:]...)
			return nil
		}
	}
	return content.ErrTypeNotFound
}

// serverWithStores returns an unauthenticated handler over the given stores.
func serverWithStores(users server.UserStore, posts content.Store) http.Handler {
	return server.NewServer(serverConfig(users, posts))
}

// failingUserStore is a user store whose listing always fails.
type failingUserStore struct {
	*testkit.Store
}

// ListUsers reports a failure.
func (failingUserStore) ListUsers(_ context.Context) ([]gouncer.User, error) {
	return nil, context.DeadlineExceeded
}

// pointsAt reports whether any value the item holds names the target, however deep it stands.
func pointsAt(held content.Values, target uuid.UUID) bool {
	for _, value := range held {
		if slices.Contains(identitiesIn(value), target) {
			return true
		}
	}
	return false
}

// identitiesIn returns every identity a stored value names, descending into containers.
func identitiesIn(value any) []uuid.UUID {
	switch held := value.(type) {
	case []any:
		var found []uuid.UUID
		for _, member := range held {
			found = append(found, identitiesIn(member)...)
		}
		return found
	case map[string]any:
		var found []uuid.UUID
		for _, member := range held {
			found = append(found, identitiesIn(member)...)
		}
		return found
	case string:
		if id, err := uuid.Parse(held); err == nil {
			return []uuid.UUID{id}
		}
	}
	return nil
}

// TargetsByIDs returns the published items of active types the identities name.
func (s *fakePostStore) TargetsByIDs(_ context.Context, ids []uuid.UUID) ([]content.Target, error) {
	if s.targetsErr != nil {
		return nil, s.targetsErr
	}
	held := make([]content.Target, 0, len(ids))
	for _, id := range ids {
		pointed, stored := s.posts[id]
		if !stored || pointed.Status != content.StatusPublished {
			continue
		}
		held = append(held, content.Target{ID: pointed.ID, Title: pointed.Title, Path: pointed.Path})
	}
	return held, nil
}

// PointingAt returns the published items pointing at the target through the field, and how many there are.
func (s *fakePostStore) PointingAt(
	_ context.Context, target uuid.UUID, field, page, perPage int,
) ([]content.Pointer, int, error) {
	if s.pointingErr != nil && s.pointingLeft == 0 {
		return nil, 0, s.pointingErr
	}
	if s.pointingLeft > 0 {
		s.pointingLeft--
	}
	key, named := s.fieldKeyed(field)
	if !named {
		return nil, 0, nil
	}
	held := s.pointersTo(target, key)
	total := len(held)
	from := (page - 1) * perPage
	if from >= total {
		return nil, total, nil
	}
	to := min(from+perPage, total)
	return held[from:to], total, nil
}

// fieldKeyed returns the key the field identity names, or reports that no declared field carries it.
func (s *fakePostStore) fieldKeyed(field int) (string, bool) {
	if s.declared == nil {
		return "", false
	}
	groups, err := s.declared.ListGroups(context.Background())
	if err != nil {
		return "", false
	}
	for _, g := range groups {
		for _, f := range g.Fields {
			if f.ID == field {
				return f.Key, true
			}
		}
	}
	return "", false
}

// pointersTo returns the published items pointing at the target through the field key, newest first.
func (s *fakePostStore) pointersTo(target uuid.UUID, key string) []content.Pointer {
	held := make([]content.Pointer, 0, len(s.posts))
	for _, item := range s.posts {
		if item.Status != content.StatusPublished || !slices.Contains(identitiesIn(item.Fields[key]), target) {
			continue
		}
		held = append(held, content.Pointer{
			ID: item.ID, Type: item.Type, Title: item.Title, Path: item.Path,
		})
	}
	slices.SortFunc(held, func(one, other content.Pointer) int {
		return strings.Compare(other.ID.String(), one.ID.String())
	})
	return held
}

// AdoptType takes the plugin's type over as the site's own.
func (s *fakeTypeStore) AdoptType(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.types {
		if s.types[i].Key == key {
			s.types[i].Origin = ""
			return nil
		}
	}
	return content.ErrTypeNotFound
}

// AdoptGroup takes the plugin's group and its fields over as the site's own.
func (s *fakeTypeStore) AdoptGroup(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.groups {
		if s.groups[i].Key != key {
			continue
		}
		s.groups[i].Origin = ""
		adoptFields(s.groups[i].Fields)
		return nil
	}
	return content.ErrGroupNotFound
}

// adoptFields clears the plugin origin from the fields and from every field standing inside them.
func adoptFields(fields []content.Field) {
	for i := range fields {
		fields[i].Origin = ""
		adoptFields(fields[i].Fields)
	}
}
