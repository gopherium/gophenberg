// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/postgres"
)

// pluginSettingsAdminFeature is the feature an administrator reads and saves a plugin's settings in the admin by.
const pluginSettingsAdminFeature = "../../test/features/features/plugin-settings-admin.feature"

// adminSettingsScenario is what one admin settings scenario keeps beside the settings scenario: each settings answer.
type adminSettingsScenario struct {
	*settingsScenario
	answers []pluginSettingsAnswer
}

// pluginSettingsAnswer is the answer the settings routes of one plugin gave one request of a scenario.
type pluginSettingsAnswer struct {
	plugin   string
	response siteResponse
}

// pluginSettingsBody is the state of one plugin and each setting it declares, as the admin API answers them.
type pluginSettingsBody struct {
	Plugin string `json:"plugin"`
	pluginState
	Settings []settingField `json:"settings"`
}

// pluginState is the status of a plugin with the step and the reason it paused at, as the admin API answers them.
type pluginState struct {
	Status       string `json:"status"`
	PausedStep   string `json:"paused_step"`
	PausedReason string `json:"paused_reason"`
}

// settingField is one setting as the admin API answers it, under the names the API gives each field.
type settingField struct {
	Key    string  `json:"key"`
	Value  *string `json:"value"`
	Set    *bool   `json:"set"`
	Source string  `json:"source"`
	Locked bool    `json:"locked"`
	Env    string  `json:"env"`
}

// settingsRejection is the code and the meta of a settings request the site rejected.
type settingsRejection struct {
	Code string        `json:"code"`
	Meta rejectionMeta `json:"meta"`
}

// rejectionMeta is what the meta of a rejected settings request names: plugin, key, variable and reason.
type rejectionMeta struct {
	Plugin string `json:"plugin"`
	Key    string `json:"key"`
	Env    string `json:"env"`
	Reason string `json:"reason"`
}

// bindSettingsAdmin binds the steps of the scenarios where an administrator reads and saves a plugin's settings.
func (s *settingsScenario) bindSettingsAdmin(scenarioContext *godog.ScenarioContext) {
	scenario := &adminSettingsScenario{settingsScenario: s}
	scenarioContext.Given(`^"([^"]*)" is saved for "([^"]*)" of "([^"]*)"$`, scenario.saveIntoDatabase)
	scenarioContext.When(`^the (?:administrator|editor) reads the settings of "([^"]*)"$`, scenario.readSettings)
	scenarioContext.When(`^the (?:administrator|editor) saves "([^"]*)" for "([^"]*)" of "([^"]*)"$`, scenario.saveSetting)
	scenarioContext.When(`^the administrator saves these settings of "([^"]*)":$`, scenario.saveTable)
	scenarioContext.When(`^the administrator sends the body "(.*)" to the settings of "([^"]*)"$`, scenario.sendBody)
	scenarioContext.When(`^the site restarts$`, scenario.restartSite)
	scenarioContext.Then(`^the settings of "([^"]*)" show "([^"]*)" as "([^"]*)" from "([^"]*)"$`, scenario.showsValue)
	scenarioContext.Then(`^the settings of "([^"]*)" show "([^"]*)" locked by "([^"]*)"$`, scenario.showsLocked)
	scenarioContext.Then(`^the settings of "([^"]*)" show the secret "([^"]*)" as (set|not set)$`, scenario.showsSecret)
	scenarioContext.Then(
		`^the settings of "([^"]*)" show the plugin paused at the step "([^"]*)", its reason reading "(.*)"$`,
		scenario.showsPaused)
	scenarioContext.Then(`^the settings of "([^"]*)" never show "([^"]*)"$`, scenario.neverShows)
	scenarioContext.Then(`^the request is rejected with (\d+) and the code "([^"]*)"$`, scenario.isRejectedWith)
	scenarioContext.Then(`^the rejection names the key "([^"]*)" locked by "([^"]*)"$`, func(key, variable string) error {
		return scenario.rejectionNames(rejectionMeta{Key: key, Env: variable})
	})
	scenarioContext.Then(`^the rejection names the key "([^"]*)" with the reason "([^"]*)"$`,
		func(key, reason string) error {
			return scenario.rejectionNames(rejectionMeta{Key: key, Reason: reason})
		})
	scenarioContext.Then(`^the rejection names the plugin "([^"]*)"$`, func(id string) error {
		return scenario.rejectionNames(rejectionMeta{Plugin: id})
	})
	scenarioContext.Then(`^the rejection names the plugin "([^"]*)" and the key "([^"]*)"$`, func(id, key string) error {
		return scenario.rejectionNames(rejectionMeta{Plugin: id, Key: key})
	})
	scenarioContext.Then(`^the rejection names the plugin "([^"]*)" with the reason "(.*)"$`,
		func(id, reason string) error {
			return scenario.rejectionNames(rejectionMeta{Plugin: id, Reason: reason})
		})
	scenarioContext.Then(`^"([^"]*)" is still saved for "([^"]*)" of "([^"]*)"$`, scenario.databaseKeeps)
}

// pluginSettingsRoute returns the address the admin reads and saves the settings of the plugin id at.
func pluginSettingsRoute(id string) string {
	return pluginListRoute + "/" + id + "/settings"
}

// saveIntoDatabase saves value for the setting key of the plugin id straight into the scenario's database.
func (a *adminSettingsScenario) saveIntoDatabase(ctx context.Context, value, key, id string) error {
	pool, err := pgxpool.New(ctx, a.env["GOPHENBERG_DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	return postgres.NewPluginSettingStore(pool).Change(ctx, id, func(map[string]string) (map[string]string, error) {
		return map[string]string{key: value}, nil
	})
}

// databaseValues returns every value the scenario's database keeps, keyed by plugin id and then by setting key.
func (a *adminSettingsScenario) databaseValues(ctx context.Context) (map[string]map[string]string, error) {
	pool, err := pgxpool.New(ctx, a.env["GOPHENBERG_DATABASE_URL"])
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	return postgres.NewPluginSettingStore(pool).Saved(ctx)
}

// databaseKeeps fails unless the scenario's database still keeps value for the setting key of the plugin id.
func (a *adminSettingsScenario) databaseKeeps(ctx context.Context, value, key, id string) error {
	values, err := a.databaseValues(ctx)
	if err != nil {
		return err
	}
	if storedValue, isStored := values[id][key]; !isStored || storedValue != value {
		return fmt.Errorf("the database keeps %q for %s of %s (stored %v), want %q", storedValue, key, id, isStored,
			value)
	}
	return nil
}

// readSettings reads the settings of the plugin id as the account the scenario signed in last, keeping the answer.
func (a *adminSettingsScenario) readSettings(id string) error {
	response, err := a.backgroundSite.get(pluginSettingsRoute(id))
	a.answers = append(a.answers, pluginSettingsAnswer{plugin: id, response: response})
	return err
}

// saveSetting saves value for the setting key of the plugin id as the account the scenario signed in last.
func (a *adminSettingsScenario) saveSetting(value, key, id string) error {
	return a.saveChange(id, map[string]string{key: value})
}

// saveTable saves the value of each row of table for the key beside it, in one save of the settings of the plugin id.
func (a *adminSettingsScenario) saveTable(id string, table *godog.Table) error {
	change := map[string]string{}
	for _, row := range tableCells(table)[1:] {
		change[row[0]] = row[1]
	}
	return a.saveChange(id, change)
}

// saveChange sends change as the body of one save of the settings of the plugin id.
func (a *adminSettingsScenario) saveChange(id string, change map[string]string) error {
	body, _ := json.Marshal(change)
	return a.sendBody(string(body), id)
}

// sendBody sends body to the settings of the plugin id as a save by the account signed in last, keeping the answer.
func (a *adminSettingsScenario) sendBody(body, id string) error {
	request, err := http.NewRequestWithContext(a.t.Context(), http.MethodPatch,
		a.backgroundSite.base+pluginSettingsRoute(id), strings.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := siteResponseOf(a.backgroundSite.client.Do(request))
	a.answers = append(a.answers, pluginSettingsAnswer{plugin: id, response: response})
	return err
}

// restartSite stops the site the scenario serves, then serves it again over the same database.
func (a *adminSettingsScenario) restartSite() error {
	if err := a.stopServing(); err != nil {
		return err
	}
	return a.serve()
}

// lastAnswer returns the last answer the settings routes gave the scenario.
func (a *adminSettingsScenario) lastAnswer() (siteResponse, error) {
	if len(a.answers) == 0 {
		return siteResponse{}, errors.New("no settings route answered the scenario, want one asked first")
	}
	return a.answers[len(a.answers)-1].response, nil
}

// lastSettingsBody returns the last settings answer and its body, failing unless it answered 200 for the plugin id.
func (a *adminSettingsScenario) lastSettingsBody(id string) (siteResponse, pluginSettingsBody, error) {
	answer, err := a.lastAnswer()
	if err != nil {
		return siteResponse{}, pluginSettingsBody{}, err
	}
	var settingsBody pluginSettingsBody
	err = json.Unmarshal(answer.body, &settingsBody)
	if err != nil || answer.status != http.StatusOK {
		return answer, settingsBody, fmt.Errorf("the settings route answered %d %s (%v), want 200", answer.status,
			answer.body, err)
	}
	if settingsBody.Plugin != id {
		return answer, settingsBody, fmt.Errorf("the settings route answered %s, want the settings of %s", answer.body,
			id)
	}
	return answer, settingsBody, nil
}

// showsSetting fails unless the last settings answer shows the setting key of the plugin id and isWanted passes it.
func (a *adminSettingsScenario) showsSetting(id, key string, isWanted func(settingField) bool, want string) error {
	answer, settingsBody, err := a.lastSettingsBody(id)
	if err != nil {
		return err
	}
	fieldIndex := slices.IndexFunc(settingsBody.Settings, func(field settingField) bool { return field.Key == key })
	if fieldIndex < 0 || !isWanted(settingsBody.Settings[fieldIndex]) {
		return fmt.Errorf("the settings of %s show %s, want %s %s", id, answer.body, key, want)
	}
	return nil
}

// pointsAt reports whether pointer points to a value equal to want.
func pointsAt[T comparable](pointer *T, want T) bool {
	return pointer != nil && *pointer == want
}

// showsValue fails unless the last settings answer shows value for the setting key of the plugin id, from source.
func (a *adminSettingsScenario) showsValue(id, key, value, source string) error {
	return a.showsSetting(id, key, func(field settingField) bool {
		return pointsAt(field.Value, value) && field.Source == source
	}, fmt.Sprintf("as %q from %s", value, source))
}

// showsLocked fails unless the last settings answer shows the setting key of the plugin id locked by variable.
func (a *adminSettingsScenario) showsLocked(id, key, variable string) error {
	return a.showsSetting(id, key, func(field settingField) bool {
		return field.Locked && field.Env == variable
	}, "locked by "+variable)
}

// showsSecret fails unless the last settings answer shows the secret key of the plugin id as set or not, with no value.
func (a *adminSettingsScenario) showsSecret(id, key, secretState string) error {
	isSet := secretState == "set"
	return a.showsSetting(id, key, func(field settingField) bool {
		return field.Value == nil && pointsAt(field.Set, isSet)
	}, "as "+secretState+" with no value")
}

// showsPaused fails unless the last settings answer shows the plugin id paused at step with reason as its whole reason.
func (a *adminSettingsScenario) showsPaused(id, step, reason string) error {
	answer, settingsBody, err := a.lastSettingsBody(id)
	if err != nil {
		return err
	}
	if want := (pluginState{Status: "paused", PausedStep: step, PausedReason: reason}); settingsBody.pluginState != want {
		return fmt.Errorf("the settings of %s show %s, want the plugin %+v", id, answer.body, want)
	}
	return nil
}

// neverShows fails unless the settings routes answered the plugin id at least once and no answer holds text.
func (a *adminSettingsScenario) neverShows(id, text string) error {
	answerCount := 0
	for _, answer := range a.answers {
		if answer.plugin != id {
			continue
		}
		answerCount++
		if strings.Contains(string(answer.response.body), text) {
			return fmt.Errorf("the settings of %s answered %s, want %q nowhere in it", id, answer.response.body, text)
		}
	}
	if answerCount == 0 {
		return fmt.Errorf("the settings routes never answered for %s, want them asked first", id)
	}
	return nil
}

// isRejectedWith fails unless the last settings answer rejected the request with status and code.
func (a *adminSettingsScenario) isRejectedWith(status int, code string) error {
	answer, err := a.lastAnswer()
	if err != nil {
		return err
	}
	var rejection settingsRejection
	err = json.Unmarshal(answer.body, &rejection)
	if answer.status != status || rejection.Code != code {
		return fmt.Errorf("the settings route answered %d %s (%v), want %d and the code %s", answer.status, answer.body,
			err, status, code)
	}
	return nil
}

// rejectionNames fails unless the meta of the last settings answer names want and nothing else a rejection names.
func (a *adminSettingsScenario) rejectionNames(want rejectionMeta) error {
	answer, err := a.lastAnswer()
	if err != nil {
		return err
	}
	var rejection settingsRejection
	err = json.Unmarshal(answer.body, &rejection)
	if err != nil || rejection.Meta != want {
		return fmt.Errorf("the settings route answered %d %s (%v), want a rejection naming %+v", answer.status,
			answer.body, err, want)
	}
	return nil
}

func TestPluginSettingsAdmin(t *testing.T) {
	t.Parallel()

	runOperatorFeature(t, pluginSettingsAdminFeature, postgresOperators())
}
