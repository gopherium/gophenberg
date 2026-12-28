// SPDX-License-Identifier: Apache-2.0

package contenttest

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
)

// slugCases are the cases over crowded slugs and a listing page past the offset range.
var slugCases = []Case{
	{"ListServesAPageBeyondWhatAnOffsetHolds", listServesAPageBeyondWhatAnOffsetHolds},
	{"UpdatesOntoACrowdedSlugAnyway", updatesOntoACrowdedSlugAnyway},
	{"UpdateNumbersAnAddressAnotherTypeHolds", updateNumbersAnAddressAnotherTypeHolds},
	{"UpdateSuffixesUnderConcurrency", updateSuffixesUnderConcurrency},
	{"ReportsASlugTakenEvenUnderTheIdentifiedOne", reportsASlugTakenEvenUnderTheIdentifiedOne},
	{"CreatesUnderACrowdedSlugAnyway", createsUnderACrowdedSlugAnyway},
}

// listServesAPageBeyondWhatAnOffsetHolds answers an empty page with the full total far past the last row.
func listServesAPageBeyondWhatAnOffsetHolds(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	MustCreate(t, s.Content, "Only Post", author)

	rows, total, err := s.Content.List(t.Context(), content.Filter{
		Type:    content.TypePost,
		OrderBy: content.OrderByDate,
		Order:   content.OrderDesc,
		Page:    30000000,
		PerPage: 100,
	})

	if err != nil {
		t.Fatalf("List() on a page past the offset range error = %v, want nil", err)
	}
	if len(rows) != 0 {
		t.Errorf("List() returned %d rows, want none that far out", len(rows))
	}
	if total != 1 {
		t.Errorf("total = %d, want the count of matching posts", total)
	}
}

// updatesOntoACrowdedSlugAnyway stores an edit under its id slug once the numbered suffixes run out.
func updatesOntoACrowdedSlugAnyway(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	for range 20 {
		MustCreate(t, s.Content, "Crowded", author)
	}
	spare := MustCreate(t, s.Content, "Spare Title", author)
	edited := spare
	edited.Slug = "crowded"

	updated, err := s.Content.Update(t.Context(), edited, spare.UpdatedAt, nil, 0)

	if err != nil {
		t.Fatalf("Update() error = %v, want nil", err)
	}
	if want := "crowded-" + strings.ReplaceAll(spare.ID.String(), "-", ""); updated.Slug != want {
		t.Errorf("Slug = %q, want %q", updated.Slug, want)
	}
}

// updateNumbersAnAddressAnotherTypeHolds numbers a page whose address a nested post already answers at.
func updateNumbersAnAddressAnotherTypeHolds(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	RegisterPageType(t, s.Types)
	nestingType := nestingPosts(t, s.Types)
	parent := StoreItem(t, s.Content, nestingType, nil, "Pages", author)
	child := StoreItem(t, s.Content, nestingType, &parent, "Team", author)
	page := MustNest(t, s.Content, nil, "", author)
	version := page.UpdatedAt
	page.Slug = "team"

	updated, err := s.Content.Update(t.Context(), page, version, nil, 0)

	if err != nil {
		t.Fatalf("Update() error = %v, want nil", err)
	}
	if child.Path != "pages/team" || updated.Path != "pages/team-2" {
		t.Errorf("post path = %q, page path = %q, want pages/team and pages/team-2", child.Path, updated.Path)
	}
}

// updateSuffixesUnderConcurrency gives posts moved onto one slug at once distinct slugs.
func updateSuffixesUnderConcurrency(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	posts := make([]content.Content, 6)
	for i := range posts {
		posts[i] = MustCreate(t, s.Content, "", author)
	}
	slugs := make([]string, len(posts))
	errs := make([]error, len(posts))

	var wg sync.WaitGroup
	for i, p := range posts {
		wg.Go(func() {
			p.Slug = "race"
			updated, err := s.Content.Update(t.Context(), p, p.UpdatedAt, nil, 0)
			slugs[i], errs[i] = updated.Slug, err
		})
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent Update(%d) error = %v, want nil", i, err)
		}
	}
	if distinctSlugs := slices.Compact(slices.Sorted(slices.Values(slugs))); len(distinctSlugs) != len(posts) {
		t.Errorf("slugs = %q, want %d distinct ones", slugs, len(posts))
	}
}

// reportsASlugTakenEvenUnderTheIdentifiedOne refuses a post once its suffixes and its id slug are all taken.
func reportsASlugTakenEvenUnderTheIdentifiedOne(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	for range 20 {
		MustCreate(t, s.Content, "Crowded", author)
	}
	crowded := MustPost(t, "Crowded", author)
	decoy := "crowded-" + strings.ReplaceAll(crowded.ID.String(), "-", "")
	if held := MustCreate(t, s.Content, decoy, author); held.Slug != decoy {
		t.Fatalf("decoy Slug = %q, want %q", held.Slug, decoy)
	}

	_, createErr := s.Content.Create(t.Context(), crowded)

	if !errors.Is(createErr, content.ErrSlugTaken) {
		t.Errorf("Create() error = %v, want %v", createErr, content.ErrSlugTaken)
	}
}

// createsUnderACrowdedSlugAnyway stores a post under its id slug once the numbered suffixes run out.
func createsUnderACrowdedSlugAnyway(t *testing.T, s Stores) {
	author := s.AddAuthor(t, DefaultAuthor)
	for range 20 {
		MustCreate(t, s.Content, "Crowded", author)
	}

	created, err := s.Content.Create(t.Context(), MustPost(t, "Crowded", author))

	if err != nil {
		t.Fatalf("Create() error = %v, want nil", err)
	}
	if !strings.HasPrefix(created.Slug, "crowded-") {
		t.Errorf("Slug = %q, want one carrying the crowded stem", created.Slug)
	}
	if !strings.Contains(created.Slug, strings.ReplaceAll(created.ID.String(), "-", "")) {
		t.Errorf("Slug = %q, want it to carry the id of the post", created.Slug)
	}
}
