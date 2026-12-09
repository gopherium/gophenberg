// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/testdb"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// askPause is the pause between two asks to a site a test waits for.
const askPause = 50 * time.Millisecond

// backgroundSite is a site a scenario serves in the background, with a client signed in as the administrator.
type backgroundSite struct {
	base   string
	client *http.Client
	cancel context.CancelFunc
	done   chan int
	stderr *keptWatch
}

// siteResponse is the status, the headers and the body of the response the site gave one request of a scenario.
type siteResponse struct {
	status int
	header http.Header
	body   []byte
}

// errorBody is the code and the message of a request the site rejected.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"error"`
}

// initializeAdminUpdates binds the steps of the scenarios where an administrator starts an update from the admin to s.
func initializeAdminUpdates(scenarioContext *godog.ScenarioContext, s *operatorScenario) {
	scenarioContext.After(s.leaveSite)
	scenarioContext.Given(`^the database backup waits until the scenario lets it end$`, s.holdBackup)
	scenarioContext.Given(`^update:apply holds the update lock$`, s.holdUpdateLock)
	scenarioContext.Given(`^the Updates screen settings (?:are left out|are "([^"]*)" and "([^"]*)")$`,
		s.nameScreenSettings)
	scenarioContext.When(`^an administrator (starts|retries) the update to "([^"]*)" from the admin$`,
		s.startFromAdmin)
	scenarioContext.When(`^the database backup ends$`, s.endBackup)
	scenarioContext.When(`^an administrator asks the site for its settings$`, s.askForSettings)
	scenarioContext.Then(`^the site answers that the update started$`, s.acceptsStart)
	scenarioContext.Then(`^the site stops with code (\d+) and asks for a restart to start "([^"]*)"$`,
		s.stopsForRestart)
	scenarioContext.Then(`^the update status says the update to "([^"]*)" waits for its first start$`,
		s.statusWaitsForStart)
	scenarioContext.Then(`^a second start of the update to "([^"]*)" is refused with the code "([^"]*)"$`,
		s.rejectsSecondStart)
	scenarioContext.Then(`^the site refuses the start with the code "([^"]*)", saying "([^"]*)"$`, s.rejectsStart)
	scenarioContext.Then(`^the site keeps serving the build that runs$`, s.keepsServing)
	scenarioContext.Then(`^the site tells the Updates screen to ask every (\d+) milliseconds and to wait (\d+) `+
		`milliseconds for the restart$`, s.tellsUpdatesScreenTimings)
}

// serveAndSignIn serves the site in the background, no visit running a cron job, and signs the administrator in.
func (s *operatorScenario) serveAndSignIn() error {
	if err := s.holdAccount("administrator", adminEmail); err != nil {
		return err
	}
	s.env["GOPHENBERG_CRON_ON_VISITS"], s.env["GOPHENBERG_CRON_SECRET"] = "false", cronSecret
	runningSite := startBackgroundSite(s.t, s.env, s.built())
	s.backgroundSite = runningSite
	if err := awaitAnswer(runningSite); err != nil {
		return err
	}
	client, err := adminClientOf(runningSite.base)
	runningSite.client = client
	return err
}

// startBackgroundSite runs serve of thisBinary under env on a free address until it is stopped, keeping its stderr.
func startBackgroundSite(t *testing.T, env map[string]string, thisBinary binary) *backgroundSite {
	address := testkit.FreeAddr(t)
	env["GOPHENBERG_ADDR"] = address
	serveCtx, cancel := context.WithCancel(t.Context())
	runningSite := &backgroundSite{
		base: "http://" + address, client: &http.Client{Timeout: siteStartLimit}, cancel: cancel,
		done: make(chan int, 1), stderr: &keptWatch{cancel: cancel},
	}
	exits := &exitCodes{}
	program := commandLine(testkit.Getenv(env), thisBinary, exits)
	go func() {
		runningSite.done <- exits.of(program.Run(serveCtx, []string{"serve"}, strings.NewReader(""), io.Discard,
			runningSite.stderr))
	}()
	return runningSite
}

// adminClientOf returns a client of the site at base holding the session of the administrator.
func adminClientOf(base string) (*http.Client, error) {
	return clientSignedInAs(base, adminEmail)
}

// clientSignedInAs returns a client of the site at base holding the session of the account at email.
func clientSignedInAs(base, email string) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Jar: jar, Timeout: siteStartLimit}
	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": typedPassword})
	loginResponse, err := siteResponseOf(client.Post(
		base+"/api/auth/login", "application/json", bytes.NewReader(loginBody),
	))
	if err == nil && loginResponse.status != http.StatusOK {
		err = fmt.Errorf("signing %s in answered %d and %s, want 200", email, loginResponse.status, loginResponse.body)
	}
	return client, err
}

// siteResponseOf returns the status, the headers and the body of response, or err when the request got no answer.
func siteResponseOf(response *http.Response, err error) (siteResponse, error) {
	if err != nil {
		return siteResponse{}, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return siteResponse{status: response.StatusCode, header: response.Header, body: body}, err
}

// get asks the site for path as the administrator.
func (site *backgroundSite) get(path string) (siteResponse, error) {
	return siteResponseOf(site.client.Get(site.base + path))
}

// post sends body to path as the administrator.
func (site *backgroundSite) post(path, body string) (siteResponse, error) {
	return siteResponseOf(site.client.Post(site.base+path, "application/json", strings.NewReader(body)))
}

// exitCode waits for the run of the site to end on its own within the start limit, then returns the code it answered.
func (site *backgroundSite) exitCode() (int, error) {
	select {
	case code := <-site.done:
		return code, nil
	case <-time.After(siteStartLimit):
		site.cancel()
		return <-site.done, fmt.Errorf("the site still served %v after the start, want it stopped on its own", siteStartLimit)
	}
}

// stopServing stops the site the scenario serves, failing unless its run ended cleanly.
func (s *operatorScenario) stopServing() error {
	runningSite := s.backgroundSite
	if runningSite == nil {
		return errors.New("the scenario serves no site, want one serving")
	}
	s.backgroundSite = nil
	runningSite.cancel()
	if code := <-runningSite.done; code != gonsole.ExitDone {
		return fmt.Errorf("the site stopped with %d and stderr %q, want 0", code, runningSite.stderr.String())
	}
	return nil
}

// leaveSite stops the site a scenario still serves and lets go of the update lock it holds, once the scenario ends.
func (s *operatorScenario) leaveSite(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
	var stopErr error
	if s.backgroundSite != nil {
		stopErr = stopWithin(s.backgroundSite, siteStartLimit)
		s.backgroundSite = nil
	}
	if s.release != nil {
		s.release()
	}
	return ctx, stopErr
}

// stopWithin stops runningSite and waits up to limit for its run to end, failing when the run still serves after it.
func stopWithin(runningSite *backgroundSite, limit time.Duration) error {
	runningSite.cancel()
	select {
	case <-runningSite.done:
		return nil
	case <-time.After(limit):
		return fmt.Errorf("the site still served %v after it was stopped, with stderr %q, want its run ended",
			limit, runningSite.stderr.String())
	}
}

// readUpdates asks the site the scenario serves what it answers about its updates, keeping it in s.updates.
func (s *operatorScenario) readUpdates() error {
	response, err := s.backgroundSite.get("/api/updates")
	if err != nil {
		return err
	}
	if response.status != http.StatusOK {
		return fmt.Errorf("GET /api/updates answered %d and %s, want 200", response.status, response.body)
	}
	s.updates = updatesBody{body: string(response.body)}
	if err := json.Unmarshal(response.body, &s.updates); err != nil {
		return fmt.Errorf("the site answered %q, no JSON document: %w", response.body, err)
	}
	return nil
}

// pollUpdatesUntil runs check over the updates the site answers, asking again while it serves until check passes.
func (s *operatorScenario) pollUpdatesUntil(check func() error) error {
	if s.backgroundSite == nil {
		return check()
	}
	deadline := time.Now().Add(siteStartLimit)
	for {
		if err := s.readUpdates(); err != nil {
			return err
		}
		err := check()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(askPause)
	}
}

// holdBackup backs up with a pg_dump stand-in whose dump waits until the scenario writes its gate file.
func (s *operatorScenario) holdBackup() error {
	folder := s.t.TempDir()
	s.gate = filepath.Join(folder, "gate")
	bin := filepath.Join(folder, "pg_dump")
	script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then\n  echo 'pg_dump (PostgreSQL) 99.0'\n  exit 0\nfi\n" +
		"while [ ! -e '" + s.gate + "' ]; do sleep 0.05; done\nprintf 'a dump of the site database'\n"
	s.env["GOPHENBERG_PG_DUMP_BIN"] = bin
	return os.WriteFile(bin, []byte(script), 0o755)
}

// endBackup writes the gate file the pg_dump stand-in waits for, so the backup ends.
func (s *operatorScenario) endBackup() error {
	return os.WriteFile(s.gate, []byte("go on"), 0o600)
}

// holdUpdateLock takes the update lock as a running update:apply holds it, until the scenario ends.
func (s *operatorScenario) holdUpdateLock(ctx context.Context) error {
	release, err := updater.Lock(ctx, testdb.Open(s.t, s.env["GOPHENBERG_DATABASE_URL"]))
	s.release = release
	return err
}

// nameScreenSettings names how often the Updates screen asks for progress and how long it waits, empty for neither.
func (s *operatorScenario) nameScreenSettings(progress, wait string) {
	s.env["GOPHENBERG_UPDATES_SCREEN_PROGRESS_INTERVAL"] = progress
	s.env["GOPHENBERG_UPDATES_SCREEN_RESTART_WAIT"] = wait
}

// startFromAdmin serves the site and asks it, as the administrator, to start the update to release, retrying it or not.
func (s *operatorScenario) startFromAdmin(action, release string) error {
	if err := s.serveAndSignIn(); err != nil {
		return err
	}
	return s.askStart(release, action == "retries")
}

// askStart asks the site the scenario serves to start the update to release, keeping its answer in s.startResponse.
func (s *operatorScenario) askStart(release string, isRetry bool) error {
	body, _ := json.Marshal(map[string]any{"version": release, "retry": isRetry})
	response, err := s.backgroundSite.post("/api/updates/apply", string(body))
	s.startResponse = response
	return err
}

// acceptsStart fails unless the site answered 202 and the overview of its updates, naming this version running.
func (s *operatorScenario) acceptsStart() error {
	var overview updatesBody
	err := json.Unmarshal(s.startResponse.body, &overview)
	if err != nil || s.startResponse.status != http.StatusAccepted || overview.Running != version.Version() {
		return fmt.Errorf("the start answered %d and %s (%v), want 202 and the overview naming %s running",
			s.startResponse.status, s.startResponse.body, err, version.Version())
	}
	return nil
}

// stopsForRestart waits for the site to stop on its own, failing unless it exits with code and asks to start release.
func (s *operatorScenario) stopsForRestart(code int, release string) error {
	runningSite := s.backgroundSite
	if runningSite == nil {
		return errors.New("the scenario serves no site, want one serving")
	}
	exitCode, err := runningSite.exitCode()
	s.backgroundSite = nil
	s.result = testkit.Result{Code: exitCode, Stderr: runningSite.stderr.String()}
	return errors.Join(err, s.exitsWith(code), s.asksForRestart(release))
}

// statusWaitsForStart fails unless update:status says the update from this version to release waits for a start.
func (s *operatorScenario) statusWaitsForStart(release string) error {
	status, err := s.updateStatus()
	if err != nil {
		return err
	}
	held := status.Update
	if held.Step != updater.StepSwitched || held.From != version.Version() || held.To != release {
		return fmt.Errorf("update:status says %+v, want the update from %s to %s switched", held, version.Version(),
			release)
	}
	return nil
}

// rejectsSecondStart asks the site to start the update to release again, failing unless it rejects with 409 and code.
func (s *operatorScenario) rejectsSecondStart(release, code string) error {
	if err := s.askStart(release, false); err != nil {
		return err
	}
	if s.startResponse.status != http.StatusConflict {
		return fmt.Errorf("the second start answered %d and %s, want 409", s.startResponse.status,
			s.startResponse.body)
	}
	return s.rejectsStart(code, "")
}

// rejectsStart fails unless the site rejected the start with code and a message carrying text.
func (s *operatorScenario) rejectsStart(code, text string) error {
	var rejection errorBody
	err := json.Unmarshal(s.startResponse.body, &rejection)
	if err != nil || s.startResponse.status < http.StatusBadRequest || rejection.Code != code ||
		!strings.Contains(rejection.Message, text) {
		return fmt.Errorf("the start answered %d and %s (%v), want it rejected with %s saying %q",
			s.startResponse.status, s.startResponse.body, err, code, text)
	}
	return nil
}

// keepsServing fails unless the site still serves this version, then stops it and fails unless it stopped cleanly.
func (s *operatorScenario) keepsServing() error {
	if s.backgroundSite == nil {
		return errors.New("the scenario serves no site, want one serving")
	}
	response, err := s.backgroundSite.get("/api/version")
	if err == nil && (response.status != http.StatusOK || !strings.Contains(string(response.body), version.Version())) {
		err = fmt.Errorf("GET /api/version answered %d and %s, want 200 and %s", response.status, response.body,
			version.Version())
	}
	return errors.Join(err, s.stopServing())
}

// askForSettings serves the site, asks it as the administrator for its settings and keeps what it answers.
func (s *operatorScenario) askForSettings() error {
	if err := s.serveAndSignIn(); err != nil {
		return err
	}
	response, err := s.backgroundSite.get("/api/settings")
	s.settingsResponse = response
	return errors.Join(err, s.stopServing())
}

// tellsUpdatesScreenTimings fails unless the settings give the Updates screen both timings, in milliseconds.
func (s *operatorScenario) tellsUpdatesScreenTimings(progressMilliseconds, restartWaitMilliseconds int64) error {
	var screenTimings struct {
		ProgressInterval *int64 `json:"updates_progress_milliseconds"`
		RestartWait      *int64 `json:"updates_restart_wait_milliseconds"`
	}
	err := json.Unmarshal(s.settingsResponse.body, &screenTimings)
	if err != nil || screenTimings.ProgressInterval == nil || screenTimings.RestartWait == nil ||
		*screenTimings.ProgressInterval != progressMilliseconds || *screenTimings.RestartWait != restartWaitMilliseconds {
		return fmt.Errorf("the settings answered %d and %s (%v), want %d and %d milliseconds",
			s.settingsResponse.status, s.settingsResponse.body, err, progressMilliseconds, restartWaitMilliseconds)
	}
	return nil
}
