// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/gopherium/gophenberg/internal/content"
)

// newAutoDraft returns an auto-draft post authored by author.
func newAutoDraft(t *testing.T, author uuid.UUID) content.Content {
	t.Helper()
	p, err := content.NewAutoDraft(postType(), "", author)
	if err != nil {
		t.Fatalf("NewAutoDraft() error = %v, want nil", err)
	}
	return p
}

// wantRejected fails the test unless the answer is a 422 carrying the code and the message.
func wantRejected(t *testing.T, recorder *httptest.ResponseRecorder, code, message string) {
	t.Helper()
	body := decodeBody[struct {
		Code    string `json:"code"`
		Message string `json:"error"`
	}](t, recorder)
	if recorder.Code != http.StatusUnprocessableEntity || body.Code != code || body.Message != message {
		t.Errorf("answered %d with the code %q and the message %q, want %d with %q and %q",
			recorder.Code, body.Code, body.Message, http.StatusUnprocessableEntity, code, message)
	}
}

func TestPostCreateStoresTheStatusItNames(t *testing.T) {
	t.Parallel()

	for _, status := range []content.Status{content.StatusDraft, content.StatusAutoDraft} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()

			handler, posts, _ := authedPostServer(t)

			recorder := doRequest(t, handler, http.MethodPost, "/api/content", `{"title":"","status":"`+string(status)+`"}`)

			if recorder.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusCreated, recorder.Body.String())
			}
			body := decodeBody[postBody](t, recorder)
			if body.Status != string(status) || posts.posts[body.ID].Status != status {
				t.Errorf("answered %q and stored %q, want %q twice", body.Status, posts.posts[body.ID].Status, status)
			}
			if body.Slug != "untitled" {
				t.Errorf("slug = %q, want untitled", body.Slug)
			}
		})
	}
}

func TestPostCreateRejectsAStatusNoNewItemTakes(t *testing.T) {
	t.Parallel()

	for _, status := range []string{"pending", "private", "scheduled", "published", "trash"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()

			handler, posts, _ := authedPostServer(t)

			recorder := doRequest(t, handler, http.MethodPost, "/api/content", `{"title":"Hello","status":"`+status+`"}`)

			wantRejected(t, recorder, "status_transition_not_allowed",
				"content: a new item starts as a draft or an auto-draft")
			if len(posts.posts) != 0 {
				t.Errorf("stored %d posts, want none", len(posts.posts))
			}
		})
	}
}

func TestPostCreateRejectsAnUnknownStatus(t *testing.T) {
	t.Parallel()

	handler, posts, _ := authedPostServer(t)

	recorder := doRequest(t, handler, http.MethodPost, "/api/content", `{"title":"Hello","status":"archived"}`)

	wantRejected(t, recorder, "status_unknown", "content: invalid status")
	if len(posts.posts) != 0 {
		t.Errorf("stored %d posts, want none", len(posts.posts))
	}
}

func TestPostCreateRejectsAnAutoDraftUnderAParent(t *testing.T) {
	t.Parallel()

	handler := authedNestingServer(t)
	about := createPage(t, handler, "About", "")

	recorder := doRequest(t, handler, http.MethodPost, "/api/content",
		`{"type":"page","title":"","status":"auto-draft","parent_id":"`+about.body.ID.String()+`"}`)

	wantRejected(t, recorder, "status_transition_not_allowed", "content: an auto-draft takes no parent")
}

func TestPostListLeavesAutoDraftsOutUnlessItNamesThem(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	posts.add(newPost(t, "Saved", ada.ID))
	autoDraft := posts.add(newAutoDraft(t, ada.ID))

	defaultList := decodeBody[postListBody](t, doRequest(t, handler, http.MethodGet, "/api/content?type=post", ""))
	autoDraftList := decodeBody[postListBody](t,
		doRequest(t, handler, http.MethodGet, "/api/content?type=post&status=auto-draft", ""))

	if defaultList.Total != 1 || len(defaultList.Items) != 1 || defaultList.Items[0].Title != "Saved" {
		t.Errorf("listed %+v, want the saved post alone", defaultList)
	}
	if autoDraftList.Total != 1 || len(autoDraftList.Items) != 1 || autoDraftList.Items[0].ID != autoDraft.ID {
		t.Errorf("listed %+v, want the auto-draft alone", autoDraftList)
	}
}

func TestPostPatchSavesAnAutoDraftAsADraft(t *testing.T) {
	t.Parallel()

	for name, edit := range map[string]map[string]any{
		"an edit":                 {"title": "Hello"},
		"nothing":                 {},
		"the status draft":        {"status": "draft"},
		"the status it still has": {"status": "auto-draft"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler, posts, ada := authedPostServer(t)
			autoDraft := posts.add(newAutoDraft(t, ada.ID))

			recorder := doRequest(t, handler, http.MethodPatch, "/api/content/"+autoDraft.ID.String(),
				versionedBody(t, autoDraft.UpdatedAt, edit))

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
			}
			body, stored := decodeBody[postBody](t, recorder), posts.posts[autoDraft.ID]
			if body.Status != string(content.StatusDraft) || stored.Status != content.StatusDraft {
				t.Errorf("answered %q and stored %q, want a draft twice", body.Status, stored.Status)
			}
			if !stored.UpdatedAt.After(autoDraft.UpdatedAt) {
				t.Errorf("UpdatedAt = %v, want it after %v", stored.UpdatedAt, autoDraft.UpdatedAt)
			}
		})
	}
}

func TestPostPatchPublishesAnAutoDraft(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	autoDraft := posts.add(newAutoDraft(t, ada.ID))

	recorder := doRequest(t, handler, http.MethodPatch, "/api/content/"+autoDraft.ID.String(),
		versionedBody(t, autoDraft.UpdatedAt, map[string]any{"title": "Hello", "status": "published"}))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	stored := posts.posts[autoDraft.ID]
	if stored.Status != content.StatusPublished || stored.PublishedAt == nil {
		t.Errorf("stored %+v, want it published with a date", stored)
	}
	if stored.Slug != "hello" {
		t.Errorf("Slug = %q, want hello, the slug of its title", stored.Slug)
	}
}

func TestPostPatchRejectsAMoveToAutoDraft(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	stored := posts.add(newPost(t, "Hello", ada.ID))

	recorder := doRequest(t, handler, http.MethodPatch, "/api/content/"+stored.ID.String(),
		versionedBody(t, stored.UpdatedAt, map[string]any{"status": "auto-draft"}))

	wantRejected(t, recorder, "status_transition_not_allowed", "content: invalid status transition")
}

func TestPostPatchKeepsNoRevisionOfAnAutoDraft(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	autoDraft := posts.add(newAutoDraft(t, ada.ID))

	first := doRequest(t, handler, http.MethodPatch, "/api/content/"+autoDraft.ID.String(),
		versionedBody(t, autoDraft.UpdatedAt, map[string]any{"title": "First"}))
	countAfterFirst := len(posts.revisions)
	second := doRequest(t, handler, http.MethodPatch, "/api/content/"+autoDraft.ID.String(),
		versionedBody(t, posts.posts[autoDraft.ID].UpdatedAt, map[string]any{"title": "Second"}))

	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("answered %d and %d, want %d twice", first.Code, second.Code, http.StatusOK)
	}
	if countAfterFirst != 0 {
		t.Errorf("%d revisions after the first save, want none", countAfterFirst)
	}
	if len(posts.revisions) != 1 || posts.revisions[0].Title != "First" {
		t.Errorf("revisions = %+v, want the one the second save replaced", posts.revisions)
	}
}

func TestAutosaveSavesTheRequestersAutoDraftAsADraft(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	autoDraft := posts.add(newAutoDraft(t, ada.ID))

	recorder := doRequest(t, handler, http.MethodPost, "/api/content/"+autoDraft.ID.String()+"/autosave",
		autosavePayload(t, autoDraft.UpdatedAt))

	body, stored := decodeBody[autosaveBody](t, recorder), posts.posts[autoDraft.ID]
	if body.Target != "post" || body.Status != string(content.StatusDraft) {
		t.Errorf("answered %+v, want the post written in place as a draft", body)
	}
	if stored.Title != "Buffered" || stored.Status != content.StatusDraft {
		t.Errorf("stored %+v, want a draft holding the buffer", stored)
	}
}

func TestAutosaveWithoutNewWordsLeavesAnAutoDraftAsItIs(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		versionAge time.Duration
		target     string
	}{
		"from the stored version": {0, "post"},
		"from an older version":   {time.Minute, "autosave"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler, posts, ada := authedPostServer(t)
			autoDraft := posts.add(newAutoDraft(t, ada.ID))

			recorder := doRequest(t, handler, http.MethodPost, "/api/content/"+autoDraft.ID.String()+"/autosave",
				versionedBody(t, autoDraft.UpdatedAt.Add(-tc.versionAge),
					map[string]any{"title": "", "content": "", "excerpt": ""}))

			if body := decodeBody[autosaveBody](t, recorder); body.Target != tc.target || body.Status != "auto-draft" {
				t.Errorf("answered %+v, want the target %q and the post still an auto-draft", body, tc.target)
			}
			if stored := posts.posts[autoDraft.ID]; stored.Status != content.StatusAutoDraft ||
				!stored.UpdatedAt.Equal(autoDraft.UpdatedAt) {
				t.Errorf("stored %+v, want the auto-draft as it was", stored)
			}
		})
	}
}

func TestAutosaveOnAnotherAuthorsAutoDraftParksTheWordsBesideADraft(t *testing.T) {
	t.Parallel()

	handler, posts, _ := authedPostServer(t)
	autoDraft := posts.add(newAutoDraft(t, uuid.Must(uuid.NewV7())))

	recorder := doRequest(t, handler, http.MethodPost, "/api/content/"+autoDraft.ID.String()+"/autosave",
		autosavePayload(t, autoDraft.UpdatedAt))

	if body := decodeBody[autosaveBody](t, recorder); body.Target != "autosave" || body.Status != "draft" {
		t.Errorf("answered %+v, want the words parked beside a draft", body)
	}
	stored := posts.posts[autoDraft.ID]
	if stored.Status != content.StatusDraft || stored.Title != "" || !stored.UpdatedAt.Equal(autoDraft.UpdatedAt) {
		t.Errorf("stored %+v, want a draft with its old words and its old version", stored)
	}
	if autosaves := autosavesOf(posts); len(autosaves) != 1 || autosaves[0].Title != "Buffered" {
		t.Errorf("autosaves = %+v, want the words parked", autosaves)
	}
}

func TestAutosaveParkingTheRequestersWordsSavesTheirAutoDraftAsADraft(t *testing.T) {
	t.Parallel()

	handler, posts, types, ada := typedPostServer(t)
	ratedType := postType()
	ratedType.Fields = []content.Field{{
		TypeKey: content.TypePost, Key: "rating", Label: "Rating", Kind: content.FieldKindNumber,
		Settings: map[string]any{"max": float64(10)},
	}}
	types.types = []content.Type{ratedType}
	autoDraft := posts.add(newAutoDraft(t, ada.ID))

	recorder := doRequest(t, handler, http.MethodPost, "/api/content/"+autoDraft.ID.String()+"/autosave",
		versionedBody(t, autoDraft.UpdatedAt, map[string]any{"title": "Hello", "fields": map[string]any{"rating": 50}}))

	if body := decodeBody[autosaveBody](t, recorder); body.Target != "autosave" || body.Status != "draft" {
		t.Errorf("answered %+v, want the words parked beside a draft", body)
	}
	stored := posts.posts[autoDraft.ID]
	if stored.Status != content.StatusDraft || stored.Title != "" || !stored.UpdatedAt.Equal(autoDraft.UpdatedAt) {
		t.Errorf("stored %+v, want a draft with its old words and its old version", stored)
	}
	if autosaves := autosavesOf(posts); len(autosaves) != 1 || autosaves[0].Title != "Hello" {
		t.Errorf("autosaves = %+v, want the words parked", autosaves)
	}
}

func TestAutosaveFromAnOlderVersionSavesTheAutoDraftAsADraft(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	autoDraft := posts.add(newAutoDraft(t, ada.ID))

	recorder := doRequest(t, handler, http.MethodPost, "/api/content/"+autoDraft.ID.String()+"/autosave",
		autosavePayload(t, autoDraft.UpdatedAt.Add(-time.Minute)))

	if body := decodeBody[autosaveBody](t, recorder); body.Target != "autosave" || body.Status != "draft" {
		t.Errorf("answered %+v, want the words parked beside a draft", body)
	}
	if stored := posts.posts[autoDraft.ID]; stored.Status != content.StatusDraft {
		t.Errorf("stored %+v, want a draft", stored)
	}
}

func TestAutosaveThatParksNothingLeavesTheAutoDraftAsItIs(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	autoDraft := posts.add(newAutoDraft(t, ada.ID))
	posts.saveAutosaveErr = context.DeadlineExceeded

	recorder := doRequest(t, handler, http.MethodPost, "/api/content/"+autoDraft.ID.String()+"/autosave",
		autosavePayload(t, autoDraft.UpdatedAt.Add(-time.Minute)))

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if stored := posts.posts[autoDraft.ID]; stored.Status != content.StatusAutoDraft {
		t.Errorf("stored %+v, want the auto-draft as it was", stored)
	}
}

func TestAutosaveGetAnswersTheStatusOfThePost(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	pendingPost := newPost(t, "Hello", ada.ID)
	pendingPost.Status = content.StatusPending
	stored := posts.add(pendingPost)
	doRequest(t, handler, http.MethodPost, "/api/content/"+stored.ID.String()+"/autosave",
		autosavePayload(t, stored.UpdatedAt))

	recorder := doRequest(t, handler, http.MethodGet, "/api/content/"+stored.ID.String()+"/autosave", "")

	if body := decodeBody[autosaveBody](t, recorder); body.Title != "Buffered" || body.Status != "pending" {
		t.Errorf("answered %+v, want the parked words and the status pending", body)
	}
}
