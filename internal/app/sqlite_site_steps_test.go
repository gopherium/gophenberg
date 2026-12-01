// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/cucumber/godog"
)

const (
	// sqliteSiteFeature is the feature a site that serves from a SQLite file answers to.
	sqliteSiteFeature = "../../test/features/features/sqlite-site.feature"
	// secondStartVersion is the version a second start of an update asks for.
	secondStartVersion = "9.9.9"
)

// sqliteSiteScenario is what one SQLite site scenario keeps beside the operator scenario: the cron address's response.
type sqliteSiteScenario struct {
	*operatorScenario
	cronResponse siteResponse
}

// initializeSQLiteSite binds the steps of the scenarios where the site serves from a SQLite file to s.
func initializeSQLiteSite(scenarioContext *godog.ScenarioContext, s *operatorScenario) {
	scenario := &sqliteSiteScenario{operatorScenario: s}
	pausingSteps := &pausingScenario{operatorScenario: s}
	scenarioContext.Given(`^the site runs its cron jobs only through the cron address$`,
		scenario.runCronOnlyThroughTheAddress)
	scenarioContext.Given(`^the site serves$`, pausingSteps.serve)
	scenarioContext.When(`^the site is started$`, scenario.startSite)
	scenarioContext.Then(`^the site stops with code (\d+)$`, scenario.exitsWith)
	scenarioContext.Then(`^"([^"]*)" signs in to the site with that password$`, scenario.signsIn)
	scenarioContext.When(`^the host's cron calls the cron address with the cron secret$`, scenario.callCron)
	scenarioContext.Then(`^the cron address answers that no job failed$`, scenario.noJobFailed)
	scenarioContext.Then(`^the start is rejected with the reason "([^"]*)"$`, scenario.startIsRejectedWith)
	scenarioContext.Then(`^a second start is rejected with the reason "([^"]*)"$`, scenario.secondStartIsRejectedWith)
	scenarioContext.Then(`^the Updates overview names the reason "([^"]*)"$`, scenario.overviewNamesTheReason)
}

// runCronOnlyThroughTheAddress turns the cron runs on visits off and sets the cron secret the cron address asks for.
func (q *sqliteSiteScenario) runCronOnlyThroughTheAddress() {
	q.env["GOPHENBERG_CRON_ON_VISITS"], q.env["GOPHENBERG_CRON_SECRET"] = "false", cronSecret
}

// signsIn fails unless the account at email signs in to the site the scenario serves with the typed password.
func (q *sqliteSiteScenario) signsIn(email string) error {
	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": typedPassword})
	loginResponse, err := siteResponseOf(q.backgroundSite.client.Post(
		q.backgroundSite.base+"/api/auth/login", "application/json", bytes.NewReader(loginBody),
	))
	if err != nil || loginResponse.status != http.StatusOK {
		return fmt.Errorf("signing in as %s answered %d and %s (%v), want 200", email, loginResponse.status,
			loginResponse.body, err)
	}
	return nil
}

// callCron calls the cron address of the site the scenario serves with the cron secret, keeping what it answered.
func (q *sqliteSiteScenario) callCron(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, q.backgroundSite.base+"/api/cron", nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+cronSecret)
	q.cronResponse, err = siteResponseOf(q.backgroundSite.client.Do(request))
	return err
}

// noJobFailed fails unless the cron address answered 200 and counted no failed job.
func (q *sqliteSiteScenario) noJobFailed() error {
	var cronSummary struct {
		Failed *int `json:"failed"`
	}
	err := json.Unmarshal(q.cronResponse.body, &cronSummary)
	if err != nil || q.cronResponse.status != http.StatusOK || cronSummary.Failed == nil || *cronSummary.Failed != 0 {
		return fmt.Errorf("the cron address answered %d and %s (%v), want 200 and no failed job",
			q.cronResponse.status, q.cronResponse.body, err)
	}
	return nil
}

// startIsRejectedWith fails unless the site answered the start of the update with the error code.
func (q *sqliteSiteScenario) startIsRejectedWith(code string) error {
	return q.rejectsStart(code, "")
}

// secondStartIsRejectedWith asks the site to start an update again, failing unless it answers 422 with the error code.
func (q *sqliteSiteScenario) secondStartIsRejectedWith(code string) error {
	if err := q.askStart(secondStartVersion, false); err != nil {
		return err
	}
	if q.startResponse.status != http.StatusUnprocessableEntity {
		return fmt.Errorf("the second start answered %d and %s, want 422", q.startResponse.status,
			q.startResponse.body)
	}
	return q.rejectsStart(code, "")
}

// overviewNamesTheReason asks the site the scenario serves for its updates, failing unless they name reason.
func (q *sqliteSiteScenario) overviewNamesTheReason(reason string) error {
	if err := q.readUpdates(); err != nil {
		return err
	}
	return q.saysItCannotUpdate(reason)
}

func TestSQLiteSite(t *testing.T) {
	t.Parallel()

	runOperatorFeature(t, sqliteSiteFeature, sqliteOperators())
}
