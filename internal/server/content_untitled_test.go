// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"cmp"
	"net/http"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
)

func TestPostPatchNamesAnUntitledPostAfterItsTitleOncePublishedOrPrivate(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		storedSlug string
		edit       map[string]any
		wantSlug   string
	}{
		"published": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "published"},
			wantSlug: "summer-opening-hours",
		},
		"made private": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "private"},
			wantSlug: "summer-opening-hours",
		},
		"published by an editor that sends the stored slug back": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "published", "slug": "untitled"},
			wantSlug: "summer-opening-hours",
		},
		"published by an editor that sends a numbered slug back": {
			storedSlug: "untitled-2",
			edit:       map[string]any{"title": "Summer opening hours", "status": "published", "slug": "untitled-2"},
			wantSlug:   "summer-opening-hours",
		},
		"published with an emptied slug": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "published", "slug": ""},
			wantSlug: "summer-opening-hours",
		},
		"published under a slug the author chose": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "published", "slug": "hours"},
			wantSlug: "hours",
		},
		"published under a chosen slug that looks like a numbered one": {
			edit:     map[string]any{"title": "Eight paintings", "status": "published", "slug": "untitled-8"},
			wantSlug: "untitled-8",
		},
		"published under the word untitled in place of another slug": {
			storedSlug: "blue",
			edit:       map[string]any{"title": "Eight paintings", "status": "published", "slug": "untitled"},
			wantSlug:   "untitled",
		},
		"published under a slug of no slug characters": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "published", "slug": "???"},
			wantSlug: "summer-opening-hours",
		},
		"published without a title": {
			edit:     map[string]any{"status": "published"},
			wantSlug: "untitled",
		},
		"saved as a draft": {
			edit:     map[string]any{"title": "Summer opening hours"},
			wantSlug: "untitled",
		},
		"sent to review": {
			edit:     map[string]any{"title": "Summer opening hours", "status": "pending"},
			wantSlug: "untitled",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handler, posts, ada := authedPostServer(t)
			stored := posts.add(newPost(t, "", ada.ID).Place("", cmp.Or(tc.storedSlug, "untitled")))

			recorder := doRequest(t, handler, http.MethodPatch, "/api/content/"+stored.ID.String(),
				versionedBody(t, stored.UpdatedAt, tc.edit))

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
			}
			body := decodeBody[postBody](t, recorder)
			if body.Slug != tc.wantSlug || body.Path != tc.wantSlug {
				t.Errorf("slug, path = %q, %q, want %q", body.Slug, body.Path, tc.wantSlug)
			}
		})
	}
}

func TestPostPatchKeepsTheAddressOfAnUntitledPostOncePublished(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	untitledPost := newPost(t, "", ada.ID)
	if err := untitledPost.Transition(content.StatusPublished); err != nil {
		t.Fatalf("Transition() error = %v, want nil", err)
	}
	stored := posts.add(untitledPost)
	version := stored.UpdatedAt

	for _, status := range []content.Status{content.StatusPublished, content.StatusDraft, content.StatusPublished} {
		body := decodeBody[postBody](t, doRequest(t, handler, http.MethodPatch, "/api/content/"+stored.ID.String(),
			versionedBody(t, version, map[string]any{"title": "Summer opening hours", "status": string(status)})))

		if body.Slug != "untitled" {
			t.Fatalf("Slug = %q as %s, want the address the post was published at", body.Slug, status)
		}
		version = body.UpdatedAt
	}
}

func TestPostPatchNamesAnUntitledPrivatePostOnlyWhenItIsPublished(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	untitledPost := newPost(t, "", ada.ID)
	if err := untitledPost.Transition(content.StatusPrivate); err != nil {
		t.Fatalf("Transition() error = %v, want nil", err)
	}
	stored := posts.add(untitledPost)
	version := stored.UpdatedAt

	for _, tc := range []struct {
		edit     map[string]any
		wantSlug string
	}{
		{edit: map[string]any{"title": "Summer opening hours", "status": "private"}, wantSlug: "untitled"},
		{edit: map[string]any{"excerpt": "Open until nine."}, wantSlug: "untitled"},
		{edit: map[string]any{"status": "published"}, wantSlug: "summer-opening-hours"},
	} {
		body := decodeBody[postBody](t, doRequest(t, handler, http.MethodPatch, "/api/content/"+stored.ID.String(),
			versionedBody(t, version, tc.edit)))

		if body.Slug != tc.wantSlug {
			t.Fatalf("Slug = %q after %v, want %q", body.Slug, tc.edit, tc.wantSlug)
		}
		version = body.UpdatedAt
	}
}

func TestPostPatchGivesAPostPublishedOnceWithAnEmptiedSlugTheSlugOfItsTitle(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		slug   string
		status content.Status
	}{
		"published under a slug the author chose":        {slug: "hours", status: content.StatusPublished},
		"published before it had a title":                {slug: "untitled", status: content.StatusPublished},
		"a draft again after a slug the author chose":    {slug: "hours", status: content.StatusDraft},
		"a draft again after it had no title":            {slug: "untitled", status: content.StatusDraft},
		"private after it was published without a title": {slug: "untitled", status: content.StatusPrivate},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handler, posts, ada := authedPostServer(t)
			post := newPost(t, "Summer opening hours", ada.ID).Place("", tc.slug)
			for _, status := range []content.Status{content.StatusPublished, tc.status} {
				if err := post.Transition(status); err != nil {
					t.Fatalf("Transition(%s) error = %v, want nil", status, err)
				}
			}
			stored := posts.add(post)

			body := decodeBody[postBody](t, doRequest(t, handler, http.MethodPatch, "/api/content/"+stored.ID.String(),
				versionedBody(t, stored.UpdatedAt, map[string]any{"slug": ""})))

			if body.Slug != "summer-opening-hours" || posts.posts[stored.ID].Slug != body.Slug {
				t.Errorf("Slug = %q, stored as %q, want summer-opening-hours", body.Slug, posts.posts[stored.ID].Slug)
			}
			if !body.UpdatedAt.After(stored.UpdatedAt) {
				t.Errorf("UpdatedAt = %v, want it after %v", body.UpdatedAt, stored.UpdatedAt)
			}
		})
	}
}

func TestPostPatchReportsATitleWhoseAddressIsReserved(t *testing.T) {
	t.Parallel()

	handler, posts, ada := authedPostServer(t)
	stored := posts.add(newPost(t, "", ada.ID))

	recorder := doRequest(t, handler, http.MethodPatch, "/api/content/"+stored.ID.String(),
		versionedBody(t, stored.UpdatedAt, map[string]any{"title": "Admin", "status": "published"}))

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusUnprocessableEntity, recorder.Body.String())
	}
	if code := errorCode(t, recorder); code != "address_reserved" {
		t.Errorf("code = %q, want address_reserved", code)
	}
	if kept := posts.posts[stored.ID]; kept.Status != content.StatusDraft || kept.Slug != "untitled" {
		t.Errorf("stored %q at %q, want the draft left alone", kept.Status, kept.Slug)
	}
}
