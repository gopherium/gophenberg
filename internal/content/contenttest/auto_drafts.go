// SPDX-License-Identifier: Apache-2.0

package contenttest

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/gopherium/gophenberg/internal/content"
)

// autoDraftCases are the cases over the auto-drafts, the new items nobody saved yet.
var autoDraftCases = []Case{
	{"StoresAnAutoDraft", storesAnAutoDraft},
	{"NestedListLeavesAutoDraftsOut", nestedListLeavesAutoDraftsOut},
	{"ListHoldsTheAutoDraftsItNames", listHoldsTheAutoDraftsItNames},
	{"CreateRejectsAnAutoDraftAsTheParent", createRejectsAnAutoDraftAsTheParent},
	{"UpdateRejectsAMoveUnderAnAutoDraft", updateRejectsAMoveUnderAnAutoDraft},
	{"UpdateRejectsAMoveBetweenParentsUnderAnAutoDraft", updateRejectsAMoveBetweenParentsUnderAnAutoDraft},
	{"CreateRejectsAnAutoDraftAsATarget", createRejectsAnAutoDraftAsATarget},
	{"UpdateRejectsAnAutoDraftAsATarget", updateRejectsAnAutoDraftAsATarget},
	{"DeletesTheAutoDraftsCreatedBeforeTheCutoff", deletesTheAutoDraftsCreatedBeforeTheCutoff},
	{"DeleteAutoDraftsKeepsEverySavedItem", deleteAutoDraftsKeepsEverySavedItem},
	{"SaveAutosaveMakesAnAutoDraftADraft", saveAutosaveMakesAnAutoDraftADraft},
	{"TrashesAnAutoDraftAndRestoresADraft", trashesAnAutoDraftAndRestoresADraft},
}

// typeAutoDraftCases are the cases over removing a type that holds auto-drafts.
var typeAutoDraftCases = []Case{
	{"DeletesATypeHoldingOnlyAutoDrafts", deletesATypeHoldingOnlyAutoDrafts},
	{"KeepsTheAutoDraftsOfATypeStillInUse", keepsTheAutoDraftsOfATypeStillInUse},
}

// MustCreateAutoDraft stores an auto-draft of the type created at the given time.
func MustCreateAutoDraft(
	t *testing.T, store content.Store, contentType content.Type, title string, author uuid.UUID, at time.Time,
) content.Content {
	t.Helper()
	built, err := content.NewAutoDraft(contentType, title, author)
	if err != nil {
		t.Fatalf("NewAutoDraft(%q) error = %v, want nil", title, err)
	}
	built.CreatedAt, built.UpdatedAt = at, at
	stored, err := store.Create(t.Context(), built)
	if err != nil {
		t.Fatalf("Create(%q) error = %v, want nil", title, err)
	}
	return stored
}

// storesAnAutoDraft stores a new item with the status auto-draft and reads it back.
func storesAnAutoDraft(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)

	created := MustCreateAutoDraft(t, s.Content, PostType(), "", author, time.Now().UTC())

	read, err := s.Content.ByID(t.Context(), created.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v, want nil", err)
	}
	if created.Status != content.StatusAutoDraft || read.Status != content.StatusAutoDraft {
		t.Errorf("Create(), ByID() status = %q, %q, want %q twice", created.Status, read.Status, content.StatusAutoDraft)
	}
}

// nestedListLeavesAutoDraftsOut nests and counts every item but the auto-drafts when the filter names no status.
func nestedListLeavesAutoDraftsOut(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RegisterPageType(t, s.Types)
	about := MustNest(t, s.Content, nil, "About", author)
	MustNest(t, s.Content, &about, "Team", author)
	MustCreateAutoDraft(t, s.Content, PageType(), "Not Saved", author, time.Now().UTC())

	titles, total := listed(t, s.Content, content.Filter{Type: "page", Hierarchy: true})

	if total != 2 || !slices.Equal(titles, []string{"About", "Team"}) {
		t.Errorf("listed %v of %d, want the page and its child without the auto-draft", titles, total)
	}
}

// listHoldsTheAutoDraftsItNames lists and counts the auto-drafts alone when the filter names their status.
func listHoldsTheAutoDraftsItNames(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	MustCreate(t, s.Content, "Draft", author)
	MustCreateAutoDraft(t, s.Content, PostType(), "Not Saved", author, time.Now().UTC())

	titles, total := listed(t, s.Content, content.Filter{Statuses: []content.Status{content.StatusAutoDraft}})

	if total != 1 || !slices.Equal(titles, []string{"Not Saved"}) {
		t.Errorf("listed %v of %d, want the auto-draft alone", titles, total)
	}
}

// withDraftStatus returns the item with the status draft in place of the stored one.
func withDraftStatus(item content.Content) content.Content {
	item.Status = content.StatusDraft
	return item
}

// createRejectsAnAutoDraftAsTheParent rejects a child filed under an auto-draft with the bare sentinel.
func createRejectsAnAutoDraftAsTheParent(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RegisterPageType(t, s.Types)
	parent := withDraftStatus(MustCreateAutoDraft(t, s.Content, PageType(), "About", author, time.Now().UTC()))

	_, err := s.Content.Create(t.Context(), StalePage(t, &parent, "Team", author))

	if err == nil || err.Error() != content.ErrParentType.Error() {
		t.Errorf("Create() error = %v, want the bare %v", err, content.ErrParentType)
	}
}

// updateRejectsAMoveUnderAnAutoDraft rejects moving a top-level item under an auto-draft.
func updateRejectsAMoveUnderAnAutoDraft(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RegisterPageType(t, s.Types)
	parent := withDraftStatus(MustCreateAutoDraft(t, s.Content, PageType(), "About", author, time.Now().UTC()))
	team := MustNest(t, s.Content, nil, "Team", author)

	wantMoveRejected(t, s, team, parent)
}

// updateRejectsAMoveBetweenParentsUnderAnAutoDraft rejects moving a child from its parent to an auto-draft.
func updateRejectsAMoveBetweenParentsUnderAnAutoDraft(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RegisterPageType(t, s.Types)
	about := MustNest(t, s.Content, nil, "About", author)
	team := MustNest(t, s.Content, &about, "Team", author)
	parent := withDraftStatus(MustCreateAutoDraft(t, s.Content, PageType(), "Archive", author, time.Now().UTC()))

	wantMoveRejected(t, s, team, parent)
}

// wantMoveRejected fails unless the store rejects moving the item under the parent as one of the wrong type.
func wantMoveRejected(t *testing.T, s Stores, item, parent content.Content) {
	t.Helper()
	moved, err := content.Reparent(PageType(), item, &parent, 0)
	if err != nil {
		t.Fatalf("Reparent() error = %v, want nil", err)
	}
	moved.UpdatedAt = item.UpdatedAt.Add(time.Second)

	_, err = s.Content.Update(t.Context(), moved, item.UpdatedAt, nil, 0)

	if !errors.Is(err, content.ErrParentType) {
		t.Errorf("Update() error = %v, want %v", err, content.ErrParentType)
	}
}

// createRejectsAnAutoDraftAsATarget rejects a new item pointing at an auto-draft.
func createRejectsAnAutoDraftAsATarget(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RelateToCategories(t, s.Types)
	news := MustCreateAutoDraft(t, s.Content, CategoryType(), "News", author, time.Now().UTC())
	built := MustPost(t, "Filed at once", author)
	built.Fields = content.Values{"categories": NamedTargets([]uuid.UUID{news.ID})}

	_, err := s.Content.Create(t.Context(), built)

	if !errors.Is(err, content.ErrTargetNotFound) {
		t.Errorf("Create() error = %v, want %v", err, content.ErrTargetNotFound)
	}
}

// updateRejectsAnAutoDraftAsATarget rejects an edit pointing a relation at an auto-draft.
func updateRejectsAnAutoDraftAsATarget(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RelateToCategories(t, s.Types)
	news := MustCreateAutoDraft(t, s.Content, CategoryType(), "News", author, time.Now().UTC())
	post := MustCreate(t, s.Content, "Hello world", author)
	post.Fields = content.Values{"categories": NamedTargets([]uuid.UUID{news.ID})}

	_, err := s.Content.Update(t.Context(), post, post.UpdatedAt, nil, 0)

	if !errors.Is(err, content.ErrTargetNotFound) {
		t.Errorf("Update() error = %v, want %v", err, content.ErrTargetNotFound)
	}
}

// deletesTheAutoDraftsCreatedBeforeTheCutoff deletes the older auto-drafts of every type and counts them.
func deletesTheAutoDraftsCreatedBeforeTheCutoff(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RegisterPageType(t, s.Types)
	cutoff := time.Now().UTC().Truncate(time.Microsecond).Add(-7 * 24 * time.Hour)
	oldPost := MustCreateAutoDraft(t, s.Content, PostType(), "", author, cutoff.Add(-time.Microsecond))
	oldPage := MustCreateAutoDraft(t, s.Content, PageType(), "", author, cutoff.Add(-24*time.Hour))
	cutoffPost := MustCreateAutoDraft(t, s.Content, PostType(), "", author, cutoff)
	newerPost := MustCreateAutoDraft(t, s.Content, PostType(), "", author, cutoff.Add(time.Hour))

	deleted, err := s.Content.DeleteAutoDrafts(t.Context(), cutoff)

	if err != nil || deleted != 2 {
		t.Errorf("DeleteAutoDrafts() = %d, %v, want 2 deleted and no error", deleted, err)
	}
	if StillStored(t, s.Content, oldPost) || StillStored(t, s.Content, oldPage) {
		t.Error("an auto-draft created before the cutoff is still stored, want both gone")
	}
	if !StillStored(t, s.Content, cutoffPost) || !StillStored(t, s.Content, newerPost) {
		t.Error("an auto-draft created at the cutoff or after it is gone, want both kept")
	}
}

// mustCreateWithStatus stores a post with the status, created and published at the given time.
func mustCreateWithStatus(
	t *testing.T, store content.Store, status content.Status, author uuid.UUID, at time.Time,
) content.Content {
	t.Helper()
	built := MustPost(t, "Saved "+string(status), author)
	built.Status, built.PublishedAt, built.CreatedAt, built.UpdatedAt = status, &at, at, at
	stored, err := store.Create(t.Context(), built)
	if err != nil {
		t.Fatalf("Create(%q) error = %v, want nil", built.Title, err)
	}
	return stored
}

// deleteAutoDraftsKeepsEverySavedItem deletes no item of another status, however old it is.
func deleteAutoDraftsKeepsEverySavedItem(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	monthAgo := time.Now().UTC().Add(-30 * 24 * time.Hour)
	savedItems := make([]content.Content, 0, len(content.ListedStatuses()))
	for _, status := range content.ListedStatuses() {
		savedItems = append(savedItems, mustCreateWithStatus(t, s.Content, status, author, monthAgo))
	}

	deleted, err := s.Content.DeleteAutoDrafts(t.Context(), time.Now().UTC())

	if err != nil || deleted != 0 {
		t.Errorf("DeleteAutoDrafts() = %d, %v, want nothing deleted and no error", deleted, err)
	}
	for _, item := range savedItems {
		if !StillStored(t, s.Content, item) {
			t.Errorf("the item with the status %q is gone, want it kept", item.Status)
		}
	}
}

// saveAutosaveMakesAnAutoDraftADraft makes the auto-draft a draft, all else unchanged, whoever the autosave is by.
func saveAutosaveMakesAnAutoDraftADraft(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	for _, editor := range []uuid.UUID{author, s.AddAuthor(t, "Another Writer")} {
		created := MustCreateAutoDraft(t, s.Content, PostType(), "Not Saved", author, time.Now().UTC().Add(-time.Hour))

		parkTitle(t, s, created, editor, "Parked Words")

		if deleted, err := s.Content.DeleteAutoDrafts(t.Context(), time.Now().UTC()); err != nil || deleted != 0 {
			t.Errorf("DeleteAutoDrafts() = %d, %v, want nothing deleted and no error", deleted, err)
		}
		stored, err := s.Content.ByID(t.Context(), created.ID)
		if err != nil {
			t.Fatalf("ByID() error = %v, want nil", err)
		}
		if want := withDraftStatus(created); !reflect.DeepEqual(stored, want) {
			t.Errorf("ByID() = %+v, want %+v", stored, want)
		}
		if autosave := heldAutosave(t, s, created, editor); autosave.Title != "Parked Words" {
			t.Errorf("Autosave() title = %q, want the parked words", autosave.Title)
		}
	}
}

// trashesAnAutoDraftAndRestoresADraft trashes an auto-draft and restores it as a draft.
func trashesAnAutoDraftAndRestoresADraft(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	created := MustCreateAutoDraft(t, s.Content, PostType(), "Not Saved", author, time.Now().UTC())
	Trash(t, s.Content, created)

	restored, err := s.Content.Restore(t.Context(), created.ID, time.Now().UTC())

	if err != nil || restored.Status != content.StatusDraft {
		t.Errorf("Restore() = %q, %v, want a draft and no error", restored.Status, err)
	}
}

// deletesATypeHoldingOnlyAutoDrafts removes a type together with the auto-drafts it holds.
func deletesATypeHoldingOnlyAutoDrafts(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	StoreType(t, s.Types, "car")
	post := MustCreateAutoDraft(t, s.Content, PostType(), "", author, time.Now().UTC())
	car := MustCreateAutoDraft(t, s.Content, CarType(t), "", author, time.Now().UTC())

	if err := s.Types.Delete(t.Context(), "car"); err != nil {
		t.Fatalf("Delete() error = %v, want nil", err)
	}

	if _, err := s.Types.ByKey(t.Context(), "car"); !errors.Is(err, content.ErrTypeNotFound) {
		t.Errorf("ByKey() after Delete error = %v, want %v", err, content.ErrTypeNotFound)
	}
	if StillStored(t, s.Content, car) || !StillStored(t, s.Content, post) {
		t.Error("the store lost the wrong auto-draft, want only the removed type's gone")
	}
}

// keepsTheAutoDraftsOfATypeStillInUse keeps the auto-drafts of a type a saved item still belongs to.
func keepsTheAutoDraftsOfATypeStillInUse(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	StoreType(t, s.Types, "car")
	StoreItem(t, s.Content, CarType(t), nil, "Ford Focus", author)
	created := MustCreateAutoDraft(t, s.Content, CarType(t), "", author, time.Now().UTC())

	err := s.Types.Delete(t.Context(), "car")

	if !errors.Is(err, content.ErrTypeInUse) {
		t.Errorf("Delete() error = %v, want %v", err, content.ErrTypeInUse)
	}
	if !StillStored(t, s.Content, created) {
		t.Error("the auto-draft is gone, want it kept with its type")
	}
}
