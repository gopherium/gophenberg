// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
)

// sqliteBackupFilesFeature is the feature an administrator lists, downloads and deletes SQLite backups by.
const sqliteBackupFilesFeature = "../../test/features/features/sqlite-backup-files.feature"

// sqliteBackupsRoute is the address the admin lists the backups of a SQLite site at.
const sqliteBackupsRoute = "/api/sqlite-backups"

// sqliteBackupFilesScenario is what one scenario of the backup files keeps beside the backup scenario.
type sqliteBackupFilesScenario struct {
	*backupScenario
	manualBackup backupFile
	lastResponse siteResponse
}

// backupFile is the name and the bytes of one backup in the backups folder.
type backupFile struct {
	name string
	body []byte
}

// initializeSQLiteBackupFiles binds to scenario the steps where an account lists, downloads and deletes the backups.
func initializeSQLiteBackupFiles(scenarioContext *godog.ScenarioContext, scenario *operatorScenario) {
	backupFilesScenario := &sqliteBackupFilesScenario{backupScenario: &backupScenario{operatorScenario: scenario}}
	scenarioContext.When(`^an administrator asks the site for its SQLite backups$`,
		backupFilesScenario.listBackupsAsAdministrator)
	scenarioContext.When(`^an administrator downloads the manual backup$`, backupFilesScenario.downloadManualBackup)
	scenarioContext.When(`^an administrator downloads the manual backup from byte (\d+)$`,
		backupFilesScenario.downloadManualBackupFrom)
	scenarioContext.When(`^an administrator downloads "([^"]*)"$`, backupFilesScenario.downloadByName)
	scenarioContext.When(`^the same browser asks for the manual backup from byte (\d+) again$`,
		backupFilesScenario.downloadManualBackupAgainFrom)
	scenarioContext.When(`^the same browser deletes the manual backup$`,
		backupFilesScenario.deleteManualBackupWithTheSameClient)
	scenarioContext.When(`^the editor "([^"]*)" asks the site for its SQLite backups$`,
		backupFilesScenario.listBackupsAsEditor)
	scenarioContext.When(`^the editor "([^"]*)" downloads the manual backup$`,
		backupFilesScenario.downloadManualBackupAsEditor)
	scenarioContext.When(`^an administrator deletes the manual backup$`, backupFilesScenario.deleteManualBackup)
	scenarioContext.When(`^an administrator deletes "([^"]*)"$`, backupFilesScenario.deleteByName)
	scenarioContext.When(`^the editor "([^"]*)" deletes the manual backup$`,
		backupFilesScenario.deleteManualBackupAsEditor)
	scenarioContext.Then(`^the site lists the SQLite backups "([^"]*)", "([^"]*)" and "([^"]*)", in that order$`,
		backupFilesScenario.listsBackupsInOrder)
	scenarioContext.Then(`^the download holds every byte of the manual backup$`,
		backupFilesScenario.holdsTheManualBackup)
	scenarioContext.Then(`^the download comes as an attachment named for the manual backup$`,
		backupFilesScenario.comesAsAttachmentOfTheManualBackup)
	scenarioContext.Then(`^the site logged the download of the manual backup by "([^"]*)"$`,
		backupFilesScenario.logHoldsDownloadOf)
	scenarioContext.Then(`^the site answers the part of the manual backup from byte (\d+)$`,
		backupFilesScenario.answersPartOfTheManualBackupFrom)
	scenarioContext.Then(`^the site rejects the request with the code "([^"]*)" naming "([^"]*)"$`,
		backupFilesScenario.rejectsWith)
	scenarioContext.Then(`^the manual backup is still in the backups folder$`,
		backupFilesScenario.folderHoldsTheManualBackup)
	scenarioContext.Then(`^the site answers (\d+) with the code "([^"]*)"$`, backupFilesScenario.answersWithCode)
	scenarioContext.Then(`^the site logged no download$`, backupFilesScenario.logHoldsNoDownload)
	scenarioContext.Then(`^the site answers 204 with no body$`, backupFilesScenario.answersNoContent)
	scenarioContext.Then(`^the manual backup is no longer in the backups folder$`,
		backupFilesScenario.folderLacksTheManualBackup)
	scenarioContext.Then(`^the site logged the delete of the manual backup by "([^"]*)"$`,
		backupFilesScenario.logHoldsDeletionOf)
	scenarioContext.Then(`^the site no longer lists the manual backup$`, backupFilesScenario.listLacksTheManualBackup)
	scenarioContext.Then(`^the site logged no delete$`, backupFilesScenario.logHoldsNoDeletion)
	scenarioContext.Then(`^the SQLite file still exists$`, backupFilesScenario.sqliteFileStillExists)
}

// manualBackupFile returns the one manual backup, read from the backups folder at the first ask and kept after it.
func (b *sqliteBackupFilesScenario) manualBackupFile() (backupFile, error) {
	if b.manualBackup.name != "" {
		return b.manualBackup, nil
	}
	path, err := b.oneBackupOf("manual")
	if err != nil {
		return backupFile{}, err
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return backupFile{}, err
	}
	b.manualBackup = backupFile{name: filepath.Base(path), body: body}
	return b.manualBackup, nil
}

// administratorClient returns the client of the administrator, serving the site and signing in at the first ask.
func (b *sqliteBackupFilesScenario) administratorClient() (*http.Client, error) {
	if b.backgroundSite == nil {
		if err := b.serveAndSignIn(); err != nil {
			return nil, err
		}
	}
	return b.backgroundSite.client, nil
}

// editorClient returns a client holding the session of the editor at email, serving the site when it serves none.
func (b *sqliteBackupFilesScenario) editorClient(email string) (*http.Client, error) {
	if _, err := b.administratorClient(); err != nil {
		return nil, err
	}
	return clientSignedInAs(b.backgroundSite.base, email)
}

// sameBrowserClient returns the client the administrator signed in with earlier in the scenario.
func (b *sqliteBackupFilesScenario) sameBrowserClient() (*http.Client, error) {
	if b.backgroundSite == nil {
		return nil, errors.New("the scenario serves no site, want the administrator signed in first")
	}
	return b.backgroundSite.client, nil
}

// backupPath returns the address of the backup called name.
func backupPath(name string) string {
	return sqliteBackupsRoute + "/" + name
}

// rangeFrom returns the header asking for the bytes of a file from offset to its end.
func rangeFrom(offset int) http.Header {
	return http.Header{"Range": {"bytes=" + strconv.Itoa(offset) + "-"}}
}

// send sends a request of method for path with header through client, keeping the answer as the last response.
func (b *sqliteBackupFilesScenario) send(client *http.Client, method, path string, header http.Header) error {
	request, err := http.NewRequestWithContext(b.t.Context(), method, b.backgroundSite.base+path, nil)
	if err != nil {
		return err
	}
	maps.Copy(request.Header, header)
	b.lastResponse, err = siteResponseOf(client.Do(request))
	return err
}

// sendForManualBackup sends a request of method for the manual backup with header through client.
func (b *sqliteBackupFilesScenario) sendForManualBackup(client *http.Client, method string, header http.Header) error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	return b.send(client, method, backupPath(manualBackup.name), header)
}

// sendForManualBackupAsAdministrator sends a request of method for the manual backup with header as the administrator.
func (b *sqliteBackupFilesScenario) sendForManualBackupAsAdministrator(method string, header http.Header) error {
	client, err := b.administratorClient()
	if err != nil {
		return err
	}
	return b.sendForManualBackup(client, method, header)
}

// sendForManualBackupAsEditor sends a request of method for the manual backup as the editor at email.
func (b *sqliteBackupFilesScenario) sendForManualBackupAsEditor(email, method string) error {
	client, err := b.editorClient(email)
	if err != nil {
		return err
	}
	return b.sendForManualBackup(client, method, nil)
}

// sendForNameAsAdministrator sends a request of method for the backup called name as the administrator.
func (b *sqliteBackupFilesScenario) sendForNameAsAdministrator(method, name string) error {
	client, err := b.administratorClient()
	if err != nil {
		return err
	}
	return b.send(client, method, backupPath(name), nil)
}

// listBackupsAsAdministrator asks the site for its SQLite backups as the administrator.
func (b *sqliteBackupFilesScenario) listBackupsAsAdministrator() error {
	client, err := b.administratorClient()
	if err != nil {
		return err
	}
	return b.send(client, http.MethodGet, sqliteBackupsRoute, nil)
}

// listBackupsAsEditor asks the site for its SQLite backups as the editor at email.
func (b *sqliteBackupFilesScenario) listBackupsAsEditor(email string) error {
	client, err := b.editorClient(email)
	if err != nil {
		return err
	}
	return b.send(client, http.MethodGet, sqliteBackupsRoute, nil)
}

// downloadManualBackup asks for the whole manual backup as the administrator.
func (b *sqliteBackupFilesScenario) downloadManualBackup() error {
	return b.sendForManualBackupAsAdministrator(http.MethodGet, nil)
}

// downloadManualBackupFrom asks for the manual backup from the byte at offset as the administrator.
func (b *sqliteBackupFilesScenario) downloadManualBackupFrom(offset int) error {
	return b.sendForManualBackupAsAdministrator(http.MethodGet, rangeFrom(offset))
}

// downloadByName asks for the backup called name as the administrator.
func (b *sqliteBackupFilesScenario) downloadByName(name string) error {
	return b.sendForNameAsAdministrator(http.MethodGet, name)
}

// downloadManualBackupAgainFrom asks again for the manual backup from the byte at offset, with the same client.
func (b *sqliteBackupFilesScenario) downloadManualBackupAgainFrom(offset int) error {
	client, err := b.sameBrowserClient()
	if err != nil {
		return err
	}
	return b.sendForManualBackup(client, http.MethodGet, rangeFrom(offset))
}

// downloadManualBackupAsEditor asks for the whole manual backup as the editor at email.
func (b *sqliteBackupFilesScenario) downloadManualBackupAsEditor(email string) error {
	return b.sendForManualBackupAsEditor(email, http.MethodGet)
}

// deleteManualBackup deletes the manual backup as the administrator.
func (b *sqliteBackupFilesScenario) deleteManualBackup() error {
	return b.sendForManualBackupAsAdministrator(http.MethodDelete, nil)
}

// deleteByName deletes the backup called name as the administrator.
func (b *sqliteBackupFilesScenario) deleteByName(name string) error {
	return b.sendForNameAsAdministrator(http.MethodDelete, name)
}

// deleteManualBackupWithTheSameClient deletes the manual backup with the client the administrator signed in with.
func (b *sqliteBackupFilesScenario) deleteManualBackupWithTheSameClient() error {
	client, err := b.sameBrowserClient()
	if err != nil {
		return err
	}
	return b.sendForManualBackup(client, http.MethodDelete, nil)
}

// deleteManualBackupAsEditor deletes the manual backup as the editor at email.
func (b *sqliteBackupFilesScenario) deleteManualBackupAsEditor(email string) error {
	return b.sendForManualBackupAsEditor(email, http.MethodDelete)
}

// listedBackupNames returns the names of the backups a list answer names, failing unless it answered 200.
func listedBackupNames(response siteResponse) ([]string, error) {
	if response.status != http.StatusOK {
		return nil, fmt.Errorf("the list answered %d and %s, want 200", response.status, response.body)
	}
	var backupList struct {
		Backups []struct {
			Name string `json:"name"`
		} `json:"backups"`
	}
	if err := json.Unmarshal(response.body, &backupList); err != nil {
		return nil, fmt.Errorf("the list answered %s, no JSON document: %w", response.body, err)
	}
	names := make([]string, 0, len(backupList.Backups))
	for _, backup := range backupList.Backups {
		names = append(names, backup.Name)
	}
	return names, nil
}

// listsBackupsInOrder fails unless the last answer lists firstName, secondName and thirdName alone, in that order.
func (b *sqliteBackupFilesScenario) listsBackupsInOrder(firstName, secondName, thirdName string) error {
	names, err := listedBackupNames(b.lastResponse)
	if err != nil {
		return err
	}
	if want := []string{firstName, secondName, thirdName}; !slices.Equal(names, want) {
		return fmt.Errorf("the site lists %q, want %q", names, want)
	}
	return nil
}

// listLacksTheManualBackup asks the site for its SQLite backups again, failing when it lists the manual backup.
func (b *sqliteBackupFilesScenario) listLacksTheManualBackup() error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	client, err := b.administratorClient()
	if err != nil {
		return err
	}
	response, err := siteResponseOf(client.Get(b.backgroundSite.base + sqliteBackupsRoute))
	if err != nil {
		return err
	}
	names, err := listedBackupNames(response)
	if err == nil && slices.Contains(names, manualBackup.name) {
		err = fmt.Errorf("the site lists %q, want %s left out", names, manualBackup.name)
	}
	return err
}

// holdsTheManualBackup fails unless the last answer is 200 and every byte of the manual backup.
func (b *sqliteBackupFilesScenario) holdsTheManualBackup() error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	if b.lastResponse.status != http.StatusOK || !bytes.Equal(b.lastResponse.body, manualBackup.body) {
		return fmt.Errorf("the download answered %d and %d bytes, want 200 and the %d bytes of %s", b.lastResponse.status,
			len(b.lastResponse.body), len(manualBackup.body), manualBackup.name)
	}
	return nil
}

// comesAsAttachmentOfTheManualBackup fails unless the last answer is an attachment named for the manual backup.
func (b *sqliteBackupFilesScenario) comesAsAttachmentOfTheManualBackup() error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	contentDisposition := b.lastResponse.header.Get("Content-Disposition")
	dispositionType, parameters, err := mime.ParseMediaType(contentDisposition)
	if err != nil || dispositionType != "attachment" || parameters["filename"] != manualBackup.name {
		return fmt.Errorf("the download came with Content-Disposition %q (%v), want an attachment named %s",
			contentDisposition, err, manualBackup.name)
	}
	return nil
}

// answersPartOfTheManualBackupFrom fails unless the last answer is 206 and the manual backup from the byte at offset.
func (b *sqliteBackupFilesScenario) answersPartOfTheManualBackupFrom(offset int) error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	size := len(manualBackup.body)
	if offset >= size {
		return fmt.Errorf("the manual backup holds %d bytes, want more than %d", size, offset)
	}
	wantRange := fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size)
	contentRange := b.lastResponse.header.Get("Content-Range")
	if b.lastResponse.status != http.StatusPartialContent || contentRange != wantRange ||
		!bytes.Equal(b.lastResponse.body, manualBackup.body[offset:]) {
		return fmt.Errorf("the resume answered %d with Content-Range %q and %d bytes, want 206 with %q and %d bytes",
			b.lastResponse.status, contentRange, len(b.lastResponse.body), wantRange, size-offset)
	}
	return nil
}

// rejectsWith fails unless the last answer is 403 with code, naming capability as the one the account lacks.
func (b *sqliteBackupFilesScenario) rejectsWith(code, capability string) error {
	var rejection struct {
		Code string `json:"code"`
		Meta struct {
			Capability string `json:"capability"`
		} `json:"meta"`
	}
	err := json.Unmarshal(b.lastResponse.body, &rejection)
	if err != nil || b.lastResponse.status != http.StatusForbidden || rejection.Code != code ||
		rejection.Meta.Capability != capability {
		return fmt.Errorf("the site answered %d and %s (%v), want 403 with the code %s naming %s", b.lastResponse.status,
			b.lastResponse.body, err, code, capability)
	}
	return nil
}

// answersWithCode fails unless the last answer has status and the error code.
func (b *sqliteBackupFilesScenario) answersWithCode(status int, code string) error {
	var errorAnswer errorBody
	err := json.Unmarshal(b.lastResponse.body, &errorAnswer)
	if err != nil || b.lastResponse.status != status || errorAnswer.Code != code {
		return fmt.Errorf("the site answered %d and %s (%v), want %d with the code %s", b.lastResponse.status,
			b.lastResponse.body, err, status, code)
	}
	return nil
}

// answersNoContent fails unless the last answer is 204 with an empty body.
func (b *sqliteBackupFilesScenario) answersNoContent() error {
	if b.lastResponse.status != http.StatusNoContent || len(b.lastResponse.body) != 0 {
		return fmt.Errorf("the site answered %d and %q, want 204 and no body", b.lastResponse.status, b.lastResponse.body)
	}
	return nil
}

// folderHoldsTheManualBackup fails unless the backups folder still holds the manual backup.
func (b *sqliteBackupFilesScenario) folderHoldsTheManualBackup() error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	if err := b.stillHolds(manualBackup.name); err != nil {
		return fmt.Errorf("the backups folder lacks the manual backup: %w", err)
	}
	return nil
}

// folderLacksTheManualBackup fails when the backups folder still holds the manual backup.
func (b *sqliteBackupFilesScenario) folderLacksTheManualBackup() error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	return b.noLongerHolds(manualBackup.name)
}

// sqliteFileStillExists fails unless the scenario's SQLite file is still a file in its place.
func (b *sqliteBackupFilesScenario) sqliteFileStillExists() error {
	info, err := os.Stat(b.file())
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("the SQLite file %s is no file (%v), want it kept", b.file(), err)
	}
	return nil
}

// hasLineCarrying reports whether a line of logText carries every part.
func hasLineCarrying(logText string, parts []string) bool {
	return slices.ContainsFunc(strings.Split(logText, "\n"), func(line string) bool {
		return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(line, part) })
	})
}

// awaitLogLine waits within the start limit until the site logged a line carrying every part.
func (b *sqliteBackupFilesScenario) awaitLogLine(parts ...string) error {
	deadline := time.Now().Add(siteStartLimit)
	for !hasLineCarrying(b.backgroundSite.stderr.String(), parts) {
		if time.Now().After(deadline) {
			return fmt.Errorf("the site logged %q, want a line carrying %q", b.backgroundSite.stderr.String(), parts)
		}
		time.Sleep(askPause)
	}
	return nil
}

// logLacks fails when the site logged a line carrying message.
func (b *sqliteBackupFilesScenario) logLacks(message string) error {
	if logText := b.backgroundSite.stderr.String(); strings.Contains(logText, message) {
		return fmt.Errorf("the site logged %q, want no line carrying %q", logText, message)
	}
	return nil
}

// logHoldsDownloadOf fails unless the site logged the whole download of the manual backup by the account at email.
func (b *sqliteBackupFilesScenario) logHoldsDownloadOf(email string) error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	size := len(manualBackup.body)
	return b.awaitLogLine(fmt.Sprintf(`msg="backup download" name=%s size=%d status=200 sent_bytes=%d `,
		manualBackup.name, size, size), " email="+email+" ")
}

// logHoldsNoDownload fails when the site logged any download.
func (b *sqliteBackupFilesScenario) logHoldsNoDownload() error {
	return b.logLacks(`msg="backup download"`)
}

// logHoldsDeletionOf fails unless the site logged the delete of the manual backup by the account at email.
func (b *sqliteBackupFilesScenario) logHoldsDeletionOf(email string) error {
	manualBackup, err := b.manualBackupFile()
	if err != nil {
		return err
	}
	return b.awaitLogLine(fmt.Sprintf(`msg="backup deleted" name=%s size=%d `, manualBackup.name,
		len(manualBackup.body)), " email="+email+" ")
}

// logHoldsNoDeletion fails when the site logged any delete.
func (b *sqliteBackupFilesScenario) logHoldsNoDeletion() error {
	return b.logLacks(`msg="backup deleted"`)
}

func TestSQLiteBackupFiles(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runOperatorFeature(t, sqliteBackupFilesFeature, engine)
		})
	}
}
