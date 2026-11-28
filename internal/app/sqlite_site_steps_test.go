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

// sqliteSiteScenario is what one SQLite site scenario keeps beside the operator scenario: the cron address's answer.
type sqliteSiteScenario struct {
	*operatorScenario
	cronAnswer answered
}

// initializeSQLiteSite binds the steps of the scenarios where the site serves from a SQLite file to s.
func initializeSQLiteSite(sc *godog.ScenarioContext, s *operatorScenario) {
	scenario := &sqliteSiteScenario{operatorScenario: s}
	pausingSteps := &pausingScenario{operatorScenario: s}
	sc.Given(`^the site runs its cron jobs only through the cron address$`, scenario.runCronOnlyThroughTheAddress)
	sc.Given(`^the site serves$`, pausingSteps.serve)
	sc.When(`^the site is started$`, scenario.startSite)
	sc.Then(`^the site stops with code (\d+)$`, scenario.exitsWith)
	sc.Then(`^"([^"]*)" signs in to the site with that password$`, scenario.signsIn)
	sc.When(`^the host's cron calls the cron address with the cron secret$`, scenario.callCron)
	sc.Then(`^the cron address answers that no job failed$`, scenario.noJobFailed)
	sc.Then(`^the start is rejected with the reason "([^"]*)"$`, scenario.startIsRejectedWith)
	sc.Then(`^a second start is rejected with the reason "([^"]*)"$`, scenario.secondStartIsRejectedWith)
	sc.Then(`^the Updates overview names the reason "([^"]*)"$`, scenario.overviewNamesTheReason)
}

// runCronOnlyThroughTheAddress turns the cron runs on visits off and sets the cron secret the cron address asks for.
func (q *sqliteSiteScenario) runCronOnlyThroughTheAddress() {
	q.env["GOPHENBERG_CRON_ON_VISITS"], q.env["GOPHENBERG_CRON_SECRET"] = "false", cronSecret
}

// signsIn fails unless the account at email signs in to the site the scenario serves with the typed password.
func (q *sqliteSiteScenario) signsIn(email string) error {
	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": typedPassword})
	got, err := read(q.served.client.Post(q.served.base+"/api/auth/login", "application/json", bytes.NewReader(loginBody)))
	if err != nil || got.status != http.StatusOK {
		return fmt.Errorf("signing in as %s answered %d and %s (%v), want 200", email, got.status, got.body, err)
	}
	return nil
}

// callCron calls the cron address of the site the scenario serves with the cron secret, keeping what it answered.
func (q *sqliteSiteScenario) callCron(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, q.served.base+"/api/cron", nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+cronSecret)
	q.cronAnswer, err = read(q.served.client.Do(request))
	return err
}

// noJobFailed fails unless the cron address answered 200 and counted no failed job.
func (q *sqliteSiteScenario) noJobFailed() error {
	var cronSummary struct {
		Failed *int `json:"failed"`
	}
	err := json.Unmarshal(q.cronAnswer.body, &cronSummary)
	if err != nil || q.cronAnswer.status != http.StatusOK || cronSummary.Failed == nil || *cronSummary.Failed != 0 {
		return fmt.Errorf("the cron address answered %d and %s (%v), want 200 and no failed job", q.cronAnswer.status,
			q.cronAnswer.body, err)
	}
	return nil
}

// startIsRejectedWith fails unless the site answered the start of the update with the error code.
func (q *sqliteSiteScenario) startIsRejectedWith(code string) error {
	return q.refusesStart(code, "")
}

// secondStartIsRejectedWith asks the site to start an update again, failing unless it answers 422 with the error code.
func (q *sqliteSiteScenario) secondStartIsRejectedWith(code string) error {
	if err := q.askStart(secondStartVersion, false); err != nil {
		return err
	}
	if q.started.status != http.StatusUnprocessableEntity {
		return fmt.Errorf("the second start answered %d and %s, want 422", q.started.status, q.started.body)
	}
	return q.refusesStart(code, "")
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
