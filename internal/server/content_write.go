// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/gopherium/gouncer/authkit"

	"github.com/gopherium/gophenberg/internal/content"
)

// contentCreateRequest carries the fields a new item starts with.
type contentCreateRequest struct {
	Type     string         `json:"type"`
	Status   string         `json:"status"`
	Title    string         `json:"title"`
	Content  string         `json:"content"`
	Excerpt  string         `json:"excerpt"`
	ParentID *uuid.UUID     `json:"parent_id"`
	Fields   content.Values `json:"fields"`
}

// newContent returns a new item with the status the request names, a draft when it names none.
func (req contentCreateRequest) newContent(
	contentType content.Type, parent *content.Content, authorID uuid.UUID,
) (content.Content, error) {
	if req.Status == "" || req.Status == string(content.StatusDraft) {
		return content.New(contentType, parent, req.Title, authorID)
	}
	if _, err := content.ParseStatus(req.Status); err != nil {
		return content.Content{}, err
	}
	if req.Status != string(content.StatusAutoDraft) {
		return content.Content{}, content.Refuse(content.ErrInvalidTransition, "",
			"content: a new item starts as a draft or an auto-draft", nil)
	}
	if parent != nil {
		return content.Content{}, content.Refuse(content.ErrInvalidTransition, "",
			"content: an auto-draft takes no parent", nil)
	}
	return content.NewAutoDraft(contentType, req.Title, authorID)
}

// contentPatchRequest carries the version the edit was prepared against and the
// editable fields, where a nil field is unchanged.
type contentPatchRequest struct {
	UpdatedAt *time.Time      `json:"updated_at"`
	Title     *string         `json:"title"`
	Content   *string         `json:"content"`
	Excerpt   *string         `json:"excerpt"`
	Slug      *string         `json:"slug"`
	Status    *string         `json:"status"`
	ParentID  json.RawMessage `json:"parent_id"`
	Fields    content.Values  `json:"fields"`
}

// nesting returns the parent the request names and whether it names one at all.
func (req contentPatchRequest) nesting() (*uuid.UUID, bool, error) {
	if len(req.ParentID) == 0 {
		return nil, false, nil
	}
	if strings.TrimSpace(string(req.ParentID)) == "null" {
		return nil, true, nil
	}
	var asked uuid.UUID
	if err := json.Unmarshal(req.ParentID, &asked); err != nil {
		return nil, false, content.Refuse(content.ErrParentType, "parent_id_malformed",
			"content: malformed parent id", nil)
	}
	return &asked, true, nil
}

// applyTo edits the item, reporting whether anything changed and whether the snapshotted fields did.
func (req contentPatchRequest) applyTo(c *content.Content) (changed, contentChanged bool, err error) {
	contentChanged = req.applySnapshotted(c)
	changed = contentChanged
	if req.Slug != nil && *req.Slug != c.Slug {
		if slug := content.Slugify(*req.Slug); slug != c.Slug {
			renamed, err := c.Rename(slug)
			if err != nil {
				return false, false, err
			}
			*c, changed = renamed, true
		}
	}
	transitioned, err := applyContentStatus(c, req.Status)
	if err != nil {
		return false, false, err
	}
	if transitioned {
		return true, contentChanged, nil
	}
	if changed {
		c.UpdatedAt = time.Now().UTC()
	}
	return changed, contentChanged, nil
}

// applySnapshotted edits the revisioned fields, reporting whether any moved.
func (req contentPatchRequest) applySnapshotted(c *content.Content) bool {
	changed := false
	for field, value := range map[*string]*string{
		&c.Title:   req.Title,
		&c.Content: req.Content,
		&c.Excerpt: req.Excerpt,
	} {
		if value != nil && *field != *value {
			*field = *value
			changed = true
		}
	}
	return changed
}

// applyContentStatus transitions the item to the status the save leaves it with,
// reporting whether the status moved.
func applyContentStatus(c *content.Content, raw *string) (bool, error) {
	status, err := statusAfterSave(c.Status, raw)
	if err != nil || status == c.Status {
		return false, err
	}
	if err := c.Transition(status); err != nil {
		return false, err
	}
	return true, nil
}

// statusAfterSave returns the status the save names, the stored one when it names none, and draft for an auto-draft.
func statusAfterSave(storedStatus content.Status, raw *string) (content.Status, error) {
	status := storedStatus
	if raw != nil {
		parsed, err := content.ParseStatus(*raw)
		if err != nil {
			return "", err
		}
		status = parsed
	}
	if storedStatus == content.StatusAutoDraft && status == content.StatusAutoDraft {
		return content.StatusDraft, nil
	}
	return status, nil
}

// handleContentCreate returns an http.HandlerFunc storing a draft or an auto-draft authored by the requester.
func (s *server) handleContentCreate() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, err := authkit.Decode[contentCreateRequest](w, r)
		if err != nil {
			authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
				Message: "malformed json", Code: "body_malformed",
			})
			return
		}
		contentType, err := s.typeAsked(r, req.Type)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		parent, err := s.parentAsked(r, req.ParentID)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		identity := authkit.IdentityFromContext(r.Context())
		c, err := req.newContent(contentType, parent, identity.ID)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		if err := s.addressFree(r, c.Path, contentType.Key); err != nil {
			respondDomainError(w, err)
			return
		}
		if err := standingValues(contentType, req.Fields); err != nil {
			respondDomainError(w, err)
			return
		}
		c.Fields, c.Content, c.Excerpt = req.Fields, req.Content, req.Excerpt
		created, err := s.content.Create(r.Context(), c)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		s.respondWritten(w, r, http.StatusCreated, created)
	}
}

// parentAsked returns the stored item the request nests under, or nothing when it names none.
func (s *server) parentAsked(r *http.Request, id *uuid.UUID) (*content.Content, error) {
	if id == nil {
		return nil, nil
	}
	stored, err := s.content.ByID(r.Context(), *id)
	if errors.Is(err, content.ErrNotFound) {
		return nil, content.ErrParentType
	}
	if err != nil {
		return nil, err
	}
	return &stored, nil
}

// addressFree reports whether an address stays clear of the places other content types answer under.
func (s *server) addressFree(r *http.Request, path, ownKey string) error {
	types, err := s.types.All(r.Context())
	if err != nil {
		return err
	}
	root := content.FirstSegment(path)
	for _, t := range types {
		if t.Key != ownKey && t.RouteWord == root {
			return fmt.Errorf("%w: %s answers under %q", content.ReservedAddress(path), t.PluralLabel, root)
		}
	}
	return nil
}

// handleContentPatch returns an http.HandlerFunc applying a partial edit to an item.
func (s *server) handleContentPatch() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
				Message: "malformed content id", Code: "content_id_malformed",
			})
			return
		}
		req, err := authkit.Decode[contentPatchRequest](w, r)
		if err != nil {
			authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
				Message: "malformed json", Code: "body_malformed",
			})
			return
		}
		if req.UpdatedAt == nil {
			authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
				Message: "missing updated_at", Code: "body_field_required", Meta: map[string]any{"field": "updated_at"},
			})
			return
		}
		updated, err := s.patchContent(r, id, *req.UpdatedAt, req)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		s.respondWritten(w, r, http.StatusOK, updated)
	}
}

// versionedContent returns the stored item when it is out of the trash and still holds version.
func (s *server) versionedContent(r *http.Request, id uuid.UUID, version time.Time) (content.Content, error) {
	stored, err := s.content.ByID(r.Context(), id)
	if err != nil {
		return content.Content{}, err
	}
	if err := stored.Editable(); err != nil {
		return content.Content{}, err
	}
	if !version.Equal(stored.UpdatedAt) {
		return content.Content{}, content.ErrConflict
	}
	return stored, nil
}

// patchContent applies the edit to the stored item, snapshotting a revision when
// the type keeps them.
func (s *server) patchContent(
	r *http.Request, id uuid.UUID, version time.Time, req contentPatchRequest,
) (content.Content, error) {
	release := s.hold(id)
	defer release()
	stored, err := s.versionedContent(r, id, version)
	if err != nil {
		return content.Content{}, err
	}
	if err := refuseUnlessAuthor(r, stored.AuthorID); err != nil {
		return content.Content{}, err
	}
	previous := stored
	changed, snapshotted, err := s.applyEdit(r, &stored, req)
	if err != nil {
		return content.Content{}, err
	}
	if !changed {
		return stored, nil
	}
	if err := s.addressFree(r, stored.Path, stored.Type); err != nil {
		return content.Content{}, err
	}
	snapshot, revisionCap, err := s.revisionFor(r, previous, snapshotted)
	if err != nil {
		return content.Content{}, err
	}
	tell := s.readied(r, previous)
	updated, err := s.content.Update(r.Context(), stored, previous.UpdatedAt, snapshot, revisionCap)
	if err != nil {
		return content.Content{}, err
	}
	tell(&updated)
	return updated, nil
}

// applyEdit applies the whole edit, reporting whether the item moved and whether a snapshot is due.
func (s *server) applyEdit(
	r *http.Request, c *content.Content, req contentPatchRequest,
) (isChanged, isSnapshotDue bool, err error) {
	previous := *c
	isChanged, isSnapshotDue, err = req.applyTo(c)
	if err != nil {
		return false, false, err
	}
	haveValuesMoved, err := s.applyValues(r, c, req.Fields)
	if err != nil {
		return false, false, err
	}
	hasAddressMoved, err := s.moveAddress(r, c, previous, req)
	if err != nil {
		return false, false, err
	}
	return isChanged || haveValuesMoved || hasAddressMoved, isSnapshotDue || haveValuesMoved, nil
}

// moveAddress files the item under the parent asked and, when due, the slug of its title, reporting whether it moved.
func (s *server) moveAddress(
	r *http.Request, c *content.Content, previous content.Content, req contentPatchRequest,
) (bool, error) {
	hasParentMoved, err := s.nestAsked(r, c, req)
	if err != nil {
		return false, err
	}
	hasSlugMoved, err := req.renameUntitled(c, previous)
	return hasParentMoved || hasSlugMoved, err
}

// renameUntitled gives the item the slug of its title when the request leaves it to that, reporting whether it moved.
func (req contentPatchRequest) renameUntitled(c *content.Content, previous content.Content) (bool, error) {
	if c.PublishedAt == nil && c.Status != content.StatusPrivate {
		return false, nil
	}
	if !req.leavesSlugToTitle(*c, previous) {
		return false, nil
	}
	renamed, err := c.RenameUntitled()
	if err != nil || renamed.Slug == c.Slug {
		return false, err
	}
	renamed.UpdatedAt = time.Now().UTC()
	*c = renamed
	return true, nil
}

// leavesSlugToTitle reports whether the request empties the slug, or moves an unpublished item on without a new one.
func (req contentPatchRequest) leavesSlugToTitle(c, previous content.Content) bool {
	if req.Slug != nil && *req.Slug != previous.Slug {
		return content.SlugOf(*req.Slug) == ""
	}
	return previous.PublishedAt == nil && c.Status != previous.Status
}

// applyValues merges what the request carries and gates publishing, reporting whether the values moved.
func (s *server) applyValues(r *http.Request, c *content.Content, patch content.Values) (bool, error) {
	t, err := s.types.Active(r.Context(), c.Type)
	if err != nil {
		return false, err
	}
	if err := patch.Validate(t.Fields); err != nil {
		return false, err
	}
	merged := c.Fields.Merge(patch)
	if err := content.Concealed(t.Fields, merged, patch); err != nil {
		return false, err
	}
	pointing := *c
	pointing.Fields = merged
	if err := pointing.SelfTargeted(t.Fields); err != nil {
		return false, err
	}
	if c.Status == content.StatusPublished {
		if err := content.Filled(merged, t.Fields); err != nil {
			return false, err
		}
	}
	if sameValues(c.Fields, merged) {
		return false, nil
	}
	c.Fields, c.UpdatedAt = merged, time.Now().UTC()
	return true, nil
}

// standingValues reports why the values a fresh item carries could not stand under its type.
func standingValues(t content.Type, values content.Values) error {
	if err := values.Validate(t.Fields); err != nil {
		return err
	}
	return content.Concealed(t.Fields, values, values)
}

// sameValues reports whether two sets of field values hold the same things.
func sameValues(held, asked content.Values) bool {
	return reflect.DeepEqual(heldValues(held), heldValues(asked))
}

// heldValues returns the values an answer carries, never nil so the payload holds an object.
func heldValues(v content.Values) content.Values {
	if v == nil {
		return content.Values{}
	}
	return v
}

// payloadValues returns the values an answer carries for the item.
func payloadValues(c content.Content) content.Values {
	return heldValues(c.Fields)
}

// nestAsked moves the item under the parent the request names, reporting whether it moved.
func (s *server) nestAsked(r *http.Request, stored *content.Content, req contentPatchRequest) (bool, error) {
	askedID, names, err := req.nesting()
	if err != nil || !names || sameParent(stored.ParentID, askedID) {
		return false, err
	}
	parent, err := s.parentAsked(r, askedID)
	if err != nil {
		return false, err
	}
	contentType, err := s.types.Active(r.Context(), stored.Type)
	if err != nil {
		return false, err
	}
	height, err := s.content.Depth(r.Context(), stored.ID)
	if err != nil {
		return false, err
	}
	moved, err := content.Reparent(contentType, *stored, parent, height)
	if err != nil {
		return false, err
	}
	moved.UpdatedAt = time.Now().UTC()
	*stored = moved
	return true, nil
}

// sameParent reports whether two parents name the same item.
func sameParent(held, asked *uuid.UUID) bool {
	if held == nil || asked == nil {
		return held == asked
	}
	return *held == *asked
}

// revisionFor snapshots the previous item when its type keeps a revision of it
// and the snapshotted fields changed.
func (s *server) revisionFor(
	r *http.Request, previous content.Content, contentChanged bool,
) (*content.Revision, int, error) {
	contentType, err := s.types.Active(r.Context(), previous.Type)
	if err != nil {
		return nil, 0, err
	}
	if !contentChanged || !keepsRevisionOf(contentType, previous) {
		return nil, 0, nil
	}
	identity := authkit.IdentityFromContext(r.Context())
	revision, err := content.NewRevision(previous, content.RevisionKindRevision, identity.ID)
	if err != nil {
		return nil, 0, err
	}
	return &revision, contentType.RevisionCap, nil
}

// keepsRevisionOf reports whether the type keeps the item a save changed as a revision, never an auto-draft.
func keepsRevisionOf(contentType content.Type, previous content.Content) bool {
	return contentType.Revisions && previous.Status != content.StatusAutoDraft
}

// typeAsked returns the active type the request names, or the registry's default when it names none.
func (s *server) typeAsked(r *http.Request, key string) (content.Type, error) {
	if key == "" {
		return s.types.Default(r.Context())
	}
	asked, err := s.types.Active(r.Context(), key)
	if errors.Is(err, content.ErrTypeNotFound) {
		return content.Type{}, content.UnknownType(key)
	}
	return asked, err
}

// handleContentDelete returns an http.HandlerFunc trashing an item, or removing it
// outright when the request forces it.
func (s *server) handleContentDelete() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
				Message: "malformed content id", Code: "content_id_malformed",
			})
			return
		}
		trashed, err := s.removeContent(r, id, r.URL.Query().Get("force") == "true")
		if err != nil {
			respondDomainError(w, err)
			return
		}
		if trashed == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.respondWritten(w, r, http.StatusOK, *trashed)
	}
}

// removeContent trashes the item id, or deletes it for good when forced, returning the trashed item or nil.
func (s *server) removeContent(r *http.Request, id uuid.UUID, force bool) (*content.Content, error) {
	release := s.hold(id)
	defer release()
	before, err := s.ownedContent(r, id)
	if err != nil {
		return nil, err
	}
	tell := s.readied(r, before)
	if force {
		if err := s.content.Delete(r.Context(), id); err != nil {
			return nil, err
		}
		tell(nil)
		return nil, nil
	}
	trashed, err := s.content.Trash(r.Context(), id, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	tell(&trashed)
	return &trashed, nil
}

// handleContentRestore returns an http.HandlerFunc returning a trashed item to draft.
func (s *server) handleContentRestore() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
				Message: "malformed content id", Code: "content_id_malformed",
			})
			return
		}
		stored, err := s.ownedContent(r, id)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		if err := stored.Restore(); err != nil {
			respondDomainError(w, err)
			return
		}
		restored, err := s.content.Restore(r.Context(), id, stored.UpdatedAt)
		if err != nil {
			respondDomainError(w, err)
			return
		}
		s.respondWritten(w, r, http.StatusOK, restored)
	}
}
