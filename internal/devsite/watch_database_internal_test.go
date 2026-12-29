// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	// firstMigration is the first migration file of the plugin notes.
	firstMigration = "migrations/sqlite/00001_create.sql"
	// secondMigration is the second migration file of the plugin notes.
	secondMigration = "migrations/sqlite/00002_fill.sql"
	// thirdMigration is the third migration file of the plugin notes.
	thirdMigration = "migrations/sqlite/00003_tag.sql"
	// olderDatabaseText is what the command says when the site goes back to the copy of its database.
	olderDatabaseText = "so the site goes back to the database from before that."
	// resetAdvice is what the command says about a change it has no copy for.
	resetAdvice = "\nUndo the change, or start with a new site: gophenberg dev -reset\n"
	// goneFileAdvice is what the command says about a file that ran and is no longer there.
	goneFileAdvice = "\nA migration file that ran is gone, so the site runs no other one. Put it back, or start with a " +
		"new site: gophenberg dev -reset\n"
)

// notesPluginWithTable returns the folder of the plugin notes with its first migration file.
func notesPluginWithTable(t *testing.T) string {
	t.Helper()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{"migrations.go": notesMigrationsSource, firstMigration: "CREATE"})
	return folder
}

// addDatabaseLine adds a line to the database of cfg's site, as an author who types in the admin does.
func addDatabaseLine(t *testing.T, cfg Config, line string) {
	t.Helper()

	folder := siteFolder(t, cfg)
	writeFiles(t, folder, map[string]string{databaseName: databaseText(t, folder, databaseName) + line + "\n"})
}

// saveAndAwaitActive saves the plugin's file called name with text and waits until the plugin is active again.
func (r *commandRun) saveAndAwaitActive(t *testing.T, folder, name, text string) {
	t.Helper()

	activeCount := strings.Count(r.stdout.String(), "The plugin notes is active.")
	writeFiles(t, folder, map[string]string{name: text})
	r.awaitText(t, &r.stdout, "The plugin notes is active.", activeCount+1)
}

// removeFile removes the file called name from folder.
func removeFile(t *testing.T, folder, name string) {
	t.Helper()

	if err := os.Remove(filepath.Join(folder, name)); err != nil {
		t.Fatalf("removing %s: %v", name, err)
	}
}

// checkDatabaseLines checks that the database of cfg's site holds each of the lines the author typed.
func checkDatabaseLines(t *testing.T, cfg Config, lines ...string) {
	t.Helper()

	got := databaseText(t, siteFolder(t, cfg), databaseName)
	for _, line := range lines {
		if !strings.Contains(got, line+"\n") {
			t.Errorf("the database holds %q, want %q in it", got, line)
		}
	}
}

func TestAMigrationFileThatChangedAfterItRanGivesTheOlderDatabase(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	addDatabaseLine(t, cfg, "an hour of work")

	writeFiles(t, folder, map[string]string{firstMigration: "CREATE notes"})

	run.awaitText(t, &run.stdout, "The site runs again", 1)
	replacedDatabases, _ := filepath.Glob(filepath.Join(siteFolder(t, cfg), "site-replaced-*.db"))
	if len(replacedDatabases) != 1 {
		t.Fatalf("the replaced databases are %q, want one", replacedDatabases)
	}
	replacedName := filepath.Base(replacedDatabases[0])
	want := firstMigration + " changed, so the site is built again.\n" +
		"The migration files changed after they ran, " + olderDatabaseText + " The replaced one is kept as " +
		replacedName + ".\nThe site runs again at"
	if got := run.stdout.String(); !strings.Contains(got, want) || strings.Contains(got, "is paused") {
		t.Errorf("the command says %q, want %q and no pause", got, want)
	}
	for name, want := range map[string]string{
		databaseName: "ran 1 \"CREATE notes\"\n", replacedName: "ran 1 \"CREATE\"\nan hour of work\n",
	} {
		if got := databaseText(t, siteFolder(t, cfg), name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
}

func TestTheOlderDatabaseHoldsWhatWasTypedUntilTheFileRan(t *testing.T) {
	t.Parallel()

	for name, saveAnEarlierTry := range map[string]func(t *testing.T, run *commandRun, folder string){
		"a try that failed and was deleted": func(t *testing.T, run *commandRun, folder string) {
			writeFiles(t, folder, map[string]string{secondMigration: "CREATE TABEL"})
			run.awaitText(t, &run.stdout, "syntax error\n", 1)
			removeFile(t, folder, secondMigration)
			run.awaitText(t, &run.stdout, "The plugin notes is active.", 2)
		},
		"a try while the plugin did not register": func(t *testing.T, run *commandRun, folder string) {
			writeFiles(t, folder, map[string]string{"notes.go": failingNotesSource})
			run.awaitText(t, &run.stdout, "is paused at the step register", 1)
			writeFiles(t, folder, map[string]string{secondMigration: "INSERT"})
			run.awaitText(t, &run.stdout, "is paused at the step register", 2)
		},
		"a file the plugin did not ship yet": func(t *testing.T, run *commandRun, folder string) {
			removeFile(t, folder, "migrations.go")
			run.awaitText(t, &run.stdout, "The plugin notes is active.", 2)
			run.saveAndAwaitActive(t, folder, secondMigration, "INSERT")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			folder := notesPluginWithTable(t)
			cfg := notesConfig(t, folder)
			run := startRun(t, cfg)
			run.awaitFirstStart(t)
			addDatabaseLine(t, cfg, "the morning")
			saveAnEarlierTry(t, run, folder)
			addDatabaseLine(t, cfg, "the afternoon")
			activeCount := strings.Count(run.stdout.String(), "The plugin notes is active.")
			writeFiles(t, folder, map[string]string{
				secondMigration: "INSERT", "migrations.go": notesMigrationsSource, "notes.go": notesSourceWith(`"hello"`),
			})
			run.awaitText(t, &run.stdout, "The plugin notes is active.", activeCount+1)

			run.saveAndAwaitActive(t, folder, secondMigration, "INSERT more")

			if got := run.stdout.String(); strings.Count(got, olderDatabaseText) != 1 {
				t.Errorf("the command says %q, want the older database once", got)
			}
			checkDatabaseLines(t, cfg, "the morning", "the afternoon", `ran 2 "INSERT more"`)
		})
	}
}

func TestAChangeToAnOlderFileThatIsUndoneKeepsTheContent(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	run.saveAndAwaitActive(t, folder, secondMigration, "INSERT")
	addDatabaseLine(t, cfg, "an hour of work")

	writeFiles(t, folder, map[string]string{firstMigration: "CREATE notes"})

	run.awaitText(t, &run.stdout, "The plugin notes is paused at the step migrate: the files numbered up to 1 changed "+
		"after the site applied them"+resetAdvice, 1)
	run.saveAndAwaitActive(t, folder, firstMigration, "CREATE")
	checkDatabaseLines(t, cfg, "an hour of work")
	if got := run.stdout.String(); strings.Contains(got, olderDatabaseText) {
		t.Errorf("the command says %q, want nothing about an older database", got)
	}
}

func TestAnEarlierRunsFileThatChangedLeavesTheContentAlone(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	firstRun := startRun(t, cfg)
	firstRun.awaitFirstStart(t)
	addDatabaseLine(t, cfg, "days of work")
	firstRun.stop(t)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{firstMigration: "CREATE notes"})

	run.awaitText(t, &run.stdout, resetAdvice, 1)
	checkDatabaseLines(t, cfg, "days of work")
}

func TestAFileNumberedBelowTheOnesThatRanLeavesTheContentAloneAtEachSave(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	writeFiles(t, folder, map[string]string{thirdMigration: "TAG"})
	cfg := notesConfig(t, folder)
	firstRun := startRun(t, cfg)
	firstRun.awaitFirstStart(t)
	firstRun.stop(t)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	writeFiles(t, folder, map[string]string{secondMigration: "INSERT"})
	run.awaitText(t, &run.stdout, resetAdvice, 1)
	addDatabaseLine(t, cfg, "typed while paused")

	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"good morning"`)})

	run.awaitText(t, &run.stdout, resetAdvice, 2)
	checkDatabaseLines(t, cfg, "typed while paused")
	if got := run.stdout.String(); strings.Contains(got, olderDatabaseText) {
		t.Errorf("the command says %q, want nothing about an older database", got)
	}
}

func TestAFileSavedBeforeTheFirstStartOfAnOlderSiteCanBeFinished(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	firstRun := startRun(t, cfg)
	firstRun.awaitFirstStart(t)
	addDatabaseLine(t, cfg, "days of work")
	firstRun.stop(t)
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith("7")})
	run := startRun(t, cfg)
	run.awaitText(t, &run.stderr, "No site runs. Save a file of the plugin to try again.\n", 1)
	writeFiles(t, folder, map[string]string{secondMigration: "", "notes.go": notesSourceWith(`"hello"`)})
	run.awaitFirstStart(t)

	run.saveAndAwaitActive(t, folder, secondMigration, "INSERT")

	run.awaitText(t, &run.stdout, olderDatabaseText, 1)
	checkDatabaseLines(t, cfg, "days of work", `ran 2 "INSERT"`)
}

func TestAFileThatIsRenamedIsTheSameFile(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	run.saveAndAwaitActive(t, folder, secondMigration, "")
	if err := os.Rename(filepath.Join(folder, firstMigration), filepath.Join(folder,
		"migrations/sqlite/00001_create_notes.sql")); err != nil {
		t.Fatalf("renaming the first migration file: %v", err)
	}
	run.awaitText(t, &run.stdout, "The plugin notes is active.", 3)

	run.saveAndAwaitActive(t, folder, secondMigration, "INSERT")

	run.awaitText(t, &run.stdout, olderDatabaseText, 1)
}

func TestANewFileThatGetsALowerNumberRunsOnTheOlderDatabase(t *testing.T) {
	t.Parallel()

	for name, extraFiles := range map[string]map[string]string{
		"two files made one":      {secondMigration: "INSERT", thirdMigration: "TAG"},
		"a number that was a day": {"migrations/sqlite/20260304101530_tag.sql": "TAG"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			folder := notesPluginWithTable(t)
			writeFiles(t, folder, extraFiles)
			cfg := notesConfig(t, folder)
			run := startRun(t, cfg)
			run.awaitFirstStart(t)
			lastFile := slices.Max(slices.Collect(maps.Keys(extraFiles)))

			if err := os.Rename(filepath.Join(folder, lastFile), filepath.Join(folder, secondMigration)); err != nil {
				t.Fatalf("giving the last migration file another number: %v", err)
			}

			run.awaitText(t, &run.stdout, "The site runs again", 1)
			if got := run.stdout.String(); strings.Count(got, olderDatabaseText) != 1 || strings.Contains(got, goneFileAdvice) {
				t.Errorf("the command says %q, want the older database once and no advice", got)
			}
			if got, want := databaseText(t, siteFolder(t, cfg), databaseName), ranLines("CREATE", "TAG"); got != want {
				t.Errorf("the database holds %q, want %q", got, want)
			}
		})
	}
}

func TestAFileThatRanAndIsGoneIsNamedAndLeavesTheContentAlone(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	run.saveAndAwaitActive(t, folder, secondMigration, "INSERT")
	addDatabaseLine(t, cfg, "an hour of work")

	removeFile(t, folder, secondMigration)

	run.awaitText(t, &run.stdout, "/api/plugins/notes/"+goneFileAdvice, 1)
	run.saveAndAwaitActive(t, folder, secondMigration, "INSERT")
	checkDatabaseLines(t, cfg, "an hour of work")
	if got := run.stdout.String(); strings.Contains(got, olderDatabaseText) || strings.Count(got, goneFileAdvice) != 1 {
		t.Errorf("the command says %q, want no older database and the advice only while the file is gone", got)
	}
}

func TestATypingMistakeInAMigrationFileIsCorrectedAndSaved(t *testing.T) {
	t.Parallel()

	folder := notesPluginWithTable(t)
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{secondMigration: "CREATE TABEL"})

	run.awaitText(t, &run.stdout,
		"The plugin notes is paused at the step migrate: near \"TABEL\": syntax error\n", 1)
	run.saveAndAwaitActive(t, folder, secondMigration, "CREATE TABLE")
	if got := run.stdout.String(); strings.Contains(got, "-reset") || strings.Contains(got, olderDatabaseText) {
		t.Errorf("the command says %q, want neither a new site nor an older database", got)
	}
}

func TestADatabaseThatCannotBeReadOrCopiedIsReportedAndWaitsForTheNextSave(t *testing.T) {
	t.Parallel()

	for removedName, tc := range map[string]struct{ changedName, want string }{
		databaseName:     {secondMigration, "reading the database of the site: "},
		databaseCopyName: {firstMigration, "copying the database of the site: "},
	} {
		folder := notesPluginWithTable(t)
		cfg := notesConfig(t, folder)
		run := startRun(t, cfg)
		run.awaitFirstStart(t)
		removeFile(t, siteFolder(t, cfg), removedName)

		writeFiles(t, folder, map[string]string{tc.changedName: "ALTER"})

		run.awaitText(t, &run.stderr, tc.want, 1)
		run.awaitText(t, &run.stderr, "No site runs. Save a file of the plugin to try again.\n", 1)
	}
}
