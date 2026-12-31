// SPDX-License-Identifier: Apache-2.0

package features_test

import (
	"context"
	"fmt"
	"net/http"

	"github.com/cucumber/godog"
)

// theAutoDraftExists stores an auto-draft of the default type.
func theAutoDraftExists(ctx context.Context, title string) error {
	return theAutoDraftOfTypeExists(ctx, "post", title)
}

// theAutoDraftOfTypeExists stores an auto-draft of the type.
func theAutoDraftOfTypeExists(ctx context.Context, typeKey, title string) error {
	w, err := worldOf(ctx)
	if err != nil {
		return err
	}
	if err := storeContent(w, title, map[string]any{"type": typeKey, "status": "auto-draft"}); err != nil {
		return err
	}
	return w.expect(http.StatusCreated)
}

// theAdministratorCreatesThePostWithTheStatus stores a post with the status and leaves the answer for inspection.
func theAdministratorCreatesThePostWithTheStatus(ctx context.Context, title, status string) error {
	w, err := worldOf(ctx)
	if err != nil {
		return err
	}
	return storeContent(w, title, map[string]any{"type": "post", "status": status})
}

// theEditorSavesWithTheStatus saves the remembered item with the status, keeping the answer.
func theEditorSavesWithTheStatus(ctx context.Context, title, status string) error {
	w, err := worldOf(ctx)
	if err != nil {
		return err
	}
	stored, err := freshPost(w, title)
	if err != nil {
		return err
	}
	return w.patchJSON(contentPath+"/"+stored.ID,
		fmt.Sprintf(`{"updated_at":%q,"status":%q}`, stored.UpdatedAt, status))
}

// theItemHoldsTheStatus fails unless the remembered item is stored with the status.
func theItemHoldsTheStatus(ctx context.Context, title, want string) error {
	code, status, err := storedStatus(ctx, title)
	if err != nil {
		return err
	}
	if code != http.StatusOK || status != want {
		return fmt.Errorf("reading %q answered %d with the status %q, want %q", title, code, status, want)
	}
	return nil
}

// theItemHoldsNoRevision fails unless the remembered item keeps no revision.
func theItemHoldsNoRevision(ctx context.Context, title string) error {
	w, err := worldOf(ctx)
	if err != nil {
		return err
	}
	stored, err := freshPost(w, title)
	if err != nil {
		return err
	}
	if err := w.get(contentPath + "/" + stored.ID + "/revisions"); err != nil {
		return err
	}
	if err := w.expect(http.StatusOK); err != nil {
		return fmt.Errorf("listing the revisions: %w", err)
	}
	var revisions struct {
		Items []fieldedContent `json:"items"`
	}
	if err := w.answer.decode(&revisions); err != nil {
		return err
	}
	if len(revisions.Items) != 0 {
		return fmt.Errorf("%q holds %d revisions, want none", title, len(revisions.Items))
	}
	return nil
}

// initializeAutoDrafts registers the steps of the auto-drafts feature.
func initializeAutoDrafts(sc *godog.ScenarioContext) {
	sc.Before(provisionWorld)
	sc.After(retireWorld)
	sc.Given(`^a running Gophenberg with the default content types$`, aRunningGophenbergWithTheDefaultContentTypes)
	sc.Given(`^a signed in administrator$`, aSignedInAdministrator)
	sc.Given(`^the type "([^"]*)" labeled "([^"]*)" and "([^"]*)" under "([^"]*)"$`, theTypeExists)
	sc.Given(
		`^the type "([^"]*)" labeled "([^"]*)" and "([^"]*)" under "([^"]*)" that nests$`,
		theNestingTypeExists,
	)
	sc.Given(
		`^the "relation" field "([^"]*)" on "([^"]*)" targeting "([^"]*)" holding (one|many)$`,
		theRelationFieldHolding,
	)
	sc.Given(`^the auto-draft "([^"]*)"$`, theAutoDraftExists)
	sc.Given(`^the auto-draft (page|category|car) "([^"]*)"$`, theAutoDraftOfTypeExists)
	sc.Given(`^the post "([^"]*)"$`, thePostExists)
	sc.Given(`^the page "([^"]*)"$`, thePageExists)
	sc.When(`^the administrator lists the posts$`, theAdministratorListsThePosts)
	sc.When(`^the administrator lists the posts with the status "([^"]*)"$`, theAdministratorListsThePostsWithTheStatus)
	sc.When(`^the administrator creates the post "([^"]*)"$`, theAdministratorCreatesThePost)
	sc.When(`^the administrator creates the post "([^"]*)" with the status "([^"]*)"$`,
		theAdministratorCreatesThePostWithTheStatus)
	sc.When(`^the editor saves "([^"]*)" as "([^"]*)"$`, theEditorSavesAs)
	sc.When(`^the editor saves "([^"]*)" with the status "([^"]*)"$`, theEditorSavesWithTheStatus)
	sc.When(`^the editor autosaves "([^"]*)" as "([^"]*)"$`, func(ctx context.Context, title, newTitle string) error {
		return theEditorParkedOn(ctx, newTitle, title)
	})
	sc.When(`^the administrator publishes "([^"]*)"$`, theAdministratorPublishes)
	sc.When(`^the administrator files the page "([^"]*)" under "([^"]*)"$`, theAdministratorFilesThePageUnder)
	sc.When(`^the administrator files "([^"]*)" under "([^"]*)"$`, theAdministratorFilesUnder)
	sc.When(`^the administrator files "([^"]*)" in "([^"]*)" under "([^"]*)"$`, theAdministratorFilesInFieldUnderOne)
	sc.When(`^the administrator deletes the type "([^"]*)"$`, theAdministratorDeletesTheType)
	sc.Then(`^the list holds ((?:"[^"]*"(?:, | and )?)+)$`, theListHolds)
	sc.Then(`^"([^"]*)" holds the status "([^"]*)"$`, theItemHoldsTheStatus)
	sc.Then(`^"([^"]*)" holds no revision$`, theItemHoldsNoRevision)
	sc.Then(`^the post answers at "([^"]*)"$`, thePageAnswersAtAddress)
	sc.Then(`^"([^"]*)" is gone$`, theItemIsGone)
	sc.Then(`^the type "([^"]*)" is not listed$`, theTypeIsNotListed)
	sc.Then(`^the request is rejected with the code "([^"]*)"$`, theRequestIsRefusedWithTheCode)
}
