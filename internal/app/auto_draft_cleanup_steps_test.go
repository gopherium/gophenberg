// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/cucumber/godog"
)

// autoDraftCleanupFeature is the feature a site answers to while its cron job deletes old auto-drafts.
const autoDraftCleanupFeature = "../../test/features/features/auto-draft-cleanup.feature"

// backdateStatements move the creation of a post back by a number of days, by the kind of the engine.
var backdateStatements = map[string]string{
	postgresOperators().kind: `UPDATE core.content SET created_at = created_at - make_interval(days => $2)
		WHERE title = $1 RETURNING true`,
	sqliteOperators().kind: `UPDATE core_content SET created_at = created_at - ?2 * 86400000000
		WHERE title = ?1 RETURNING true`,
}

// bindAutoDraftCleanup binds the steps of the scenarios where the site deletes old auto-drafts.
func (p *pausingScenario) bindAutoDraftCleanup(sc *godog.ScenarioContext) {
	sc.When(`^the administrator leaves the auto-draft "([^"]*)"$`, func(title string) error {
		return p.writesDraft(title, map[string]any{"type": "post", "status": "auto-draft"})
	})
	sc.When(`^"([^"]*)" was created (\d+) days ago$`, p.backdate)
	sc.Then(`^the site still holds the post "([^"]*)"$`, func(title string) error {
		return p.checkPostResponse(title, http.StatusOK)
	})
	sc.Then(`^the site holds no post "([^"]*)"$`, func(title string) error {
		return p.checkPostResponse(title, http.StatusNotFound)
	})
}

// backdate moves the creation of the post titled title back by days.
func (p *pausingScenario) backdate(ctx context.Context, title string, days int) error {
	isStored, err := p.answers(ctx, backdateStatements[p.engine.kind], title, days)
	if err != nil || !isStored {
		return fmt.Errorf("backdating %q by %d days answered %v (%v), want true", title, days, isStored, err)
	}
	return nil
}

// checkPostResponse fails unless the site answers status to a read of the post the administrator wrote under title.
func (p *pausingScenario) checkPostResponse(title string, status int) error {
	post, err := p.held(title)
	if err != nil {
		return err
	}
	_, err = p.send(http.MethodGet, "/api/content/"+post.id, "", status)
	return err
}

func TestAutoDraftCleanup(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runOperatorFeature(t, autoDraftCleanupFeature, engine)
		})
	}
}
