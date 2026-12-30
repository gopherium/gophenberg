// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/gopherium/gophenberg/internal/themehost"
	"github.com/gopherium/gophenberg/internal/update"
)

const (
	// officialStamp is the build stamp of a binary the release workflow built, the only one an archive may replace.
	officialStamp = "official"
	// manualSteps is the page of the manual that shows how to update by hand.
	manualSteps = "https://docs.gophenberg.org/self-hosting/updates-and-backups/"
)

// ErrRefused marks a job a check before its first step rejected, its message saying why.
var ErrRefused = errors.New("updater: a check rejected the job")

// refusedError is what a check before the first step says of a job it rejects.
type refusedError struct {
	err error
}

// Error says why the check rejected the job.
func (e refusedError) Error() string {
	return e.err.Error()
}

// Unwrap returns what the check rejected the job with, beside ErrRefused.
func (e refusedError) Unwrap() []error {
	return []error{e.err, ErrRefused}
}

// checkJob rejects a job this install cannot take, before anything in the install root changes.
func (r *run) checkJob(ctx context.Context) error {
	for _, check := range r.checks(ctx) {
		if err := check(); err != nil {
			return refusedError{err: err}
		}
	}
	return nil
}

// checks returns the checks of the job in order, the ones of its kind first.
func (r *run) checks(ctx context.Context) []func() error {
	checks := []func() error{
		r.checkOfficialBuild, r.checkInstallRoot, r.checkArchive, r.checkPostgres, r.checkTheme, r.checkThemeKit,
	}
	if r.job.SiteBuild != nil {
		checks = r.siteBuildChecks()
	}
	return append(checks, r.checkCurrentBuild, r.checkNoStartPending, r.checkFoldersWritable,
		func() error { return r.checkBackup(ctx) }, r.checkFreeDisk)
}

// cannotUpdateError is what a check of the plan says of an install that cannot update itself, and why it cannot.
type cannotUpdateError struct {
	reason  Reason
	message string
}

// Error says why the install cannot update itself and what to do instead.
func (e cannotUpdateError) Error() string {
	return e.message
}

// ReasonOf returns why the install cannot update itself when err says so, empty for any other error and for none.
func ReasonOf(err error) Reason {
	var cannot cannotUpdateError
	if errors.As(err, &cannot) {
		return cannot.reason
	}
	return ""
}

// checkOfficialBuild rejects an archive for a binary the release workflow did not build, whose plugins it would drop.
func (r *run) checkOfficialBuild() error {
	switch r.job.Stamp {
	case officialStamp:
		return nil
	case linkedStamp:
		return cannotUpdateError{reason: LinkedBuild, message: "updater: this is a linked build of Gophenberg " +
			r.runningVersion() + ", which an official archive would replace without the plugins of this site, so remove " +
			"them first with plugin:remove and install them again after the update"}
	}
	return cannotUpdateError{reason: CustomBuild, message: fmt.Sprintf("updater: this is a %s build of Gophenberg "+
		"%s, which an official archive would replace without the plugins built into it, so rebuild it on Gophenberg %s",
		cmp.Or(r.job.Stamp, "custom"), r.runningVersion(), r.targetBuild())}
}

// checkInstallRoot rejects an install with no install root, like the Docker image, which only a person updates.
func (r *run) checkInstallRoot() error {
	if r.layout.Root != "" {
		return nil
	}
	return cannotUpdateError{reason: NoInstallRoot, message: fmt.Sprintf("updater: %s is empty, so this install "+
		"cannot switch builds on its own%s", r.job.Settings.names.Key("INSTALL_ROOT"), r.byHandHint(","))}
}

// byHandHint returns prefix and how to update by hand to the release of the job, empty for a job to a site build.
func (r *run) byHandHint(prefix string) string {
	if r.job.SiteBuild != nil {
		return ""
	}
	return fmt.Sprintf("%s update by hand to Gophenberg %s as %s shows", prefix, r.targetBuild(), manualSteps)
}

// checkArchive rejects a release that publishes no archive for this platform, keeping the one it publishes.
func (r *run) checkArchive() error {
	artifact, err := r.chosenUpdate.Release.ArchiveFor(update.Platform())
	if err != nil {
		return fmt.Errorf("%w, so build Gophenberg %s from source", err, r.targetBuild())
	}
	r.artifact = artifact
	return nil
}

// checkPostgres rejects a release that needs a newer PostgreSQL than the database runs.
func (r *run) checkPostgres() error {
	offer := r.chosenUpdate.Found
	if !offer.NeedsPostgreSQL {
		return nil
	}
	return fmt.Errorf("updater: Gophenberg %s needs PostgreSQL %d or newer and this database runs PostgreSQL %d, "+
		"so upgrade PostgreSQL first", offer.Version, offer.PostgreSQL, r.server.major)
}

// checkTheme rejects a site whose active theme does not load, which the start check after the switch would reject.
func (r *run) checkTheme() error {
	if r.job.ThemeError == nil {
		return nil
	}
	return fmt.Errorf("updater: the active theme does not load, so the start check of Gophenberg %s could not tell "+
		"it from a theme the new build broke, fix the theme or deactivate it first: %w", r.targetBuild(), r.job.ThemeError)
}

// checkThemeKit rejects a release that does not serve the theme kit the active theme is built on.
func (r *run) checkThemeKit() error {
	kits := r.chosenUpdate.Found.Kits
	if r.job.Kit == "" || themehost.KitsServe(kits, r.job.Kit) {
		return nil
	}
	return fmt.Errorf("updater: the active theme is built on theme kit %s, which Gophenberg %s does not serve, "+
		"so activate a theme built on one of the kits %s first", r.job.Kit, r.targetBuild(), strings.Join(kits, ", "))
}

// checkCurrentBuild rejects an install root with no current link, and a job run by a build other than the one it names.
func (r *run) checkCurrentBuild() error {
	name, err := r.layout.Named(Current)
	if err != nil {
		return fmt.Errorf("updater: %s holds no current link that names a build, so point %s at the install root "+
			"of this server%s: %w", r.layout.Root, r.job.Settings.names.Key("INSTALL_ROOT"), r.byHandHint(", or"), err)
	}
	if name == r.runningBuild() {
		return nil
	}
	return fmt.Errorf("updater: the current link of %s does not name the build of Gophenberg %s that runs this "+
		"command, so run it as %s", r.layout.Root, r.runningBuild(), filepath.Join(r.layout.Root, Current, binaryName))
}

// checkNoStartPending rejects a job while the build an earlier one switched to waits for its first start.
func (r *run) checkNoStartPending() error {
	if r.foundState.Step != StepSwitched || r.foundState.To != r.runningBuild() {
		return nil
	}
	return fmt.Errorf("updater: the switch to Gophenberg %s waits for its first start, so restart Gophenberg and let "+
		"that start check it first", r.foundState.To)
}

// checkFoldersWritable rejects an install root the job cannot write to, probing it and each folder of it that is there.
func (r *run) checkFoldersWritable() error {
	if err := r.layout.MakeData(); err != nil {
		return err
	}
	for _, dir := range r.layout.folders() {
		err := probe(dir)
		if errors.Is(err, fs.ErrNotExist) && dir != r.layout.Root {
			continue
		}
		if err != nil {
			return fmt.Errorf("updater: cannot write to %s, so give the user Gophenberg runs as read and write "+
				"access to it: %w", dir, err)
		}
	}
	return nil
}

// probe writes a file into dir, deletes it and saves dir to disk, as the steps of a job do in each folder they write.
func probe(dir string) error {
	file, err := os.CreateTemp(dir, ".update-check-*")
	if err != nil {
		return err
	}
	_ = file.Close()
	_ = os.Remove(file.Name())
	return syncFolder(dir)
}

// checkBackup rejects a job whose backup cannot be taken: no address pg_dump reads, no pg_dump or an old one.
func (r *run) checkBackup(ctx context.Context) error {
	if !r.backsUp() {
		return nil
	}
	names := r.job.Settings.names
	if _, err := dumpTarget(r.job.DatabaseURL); err != nil {
		return fmt.Errorf("updater: the backup needs %s written as a postgres:// URL, so write it as one%s",
			names.Key("DATABASE_URL"), r.backupHint())
	}
	pgDump := r.job.Settings.PgDump
	major, err := DumpMajor(ctx, pgDump)
	if err != nil {
		return fmt.Errorf("updater: the backup needs pg_dump %d or newer, so install it or point %s at it%s: %w",
			r.server.major, names.Key("PG_DUMP_BIN"), r.backupHint(), err)
	}
	if major < r.server.major {
		return fmt.Errorf("updater: the backup needs pg_dump %d or newer and %s is pg_dump %d, so install a newer "+
			"one or point %s at it%s", r.server.major, pgDump, major, names.Key("PG_DUMP_BIN"), r.backupHint())
	}
	return nil
}

// backupHint says how to update without a backup or why only a backup will do, empty for a job to a site build.
func (r *run) backupHint() string {
	switch {
	case r.job.SiteBuild != nil:
		return ""
	case r.chosenUpdate.Found.LongJump:
		return fmt.Sprintf(", since Gophenberg %s raised the minimum version past %s and only the backup can take "+
			"the site back", r.targetBuild(), r.runningVersion())
	}
	return ", or run update:apply -skip-backup to update without one"
}

// checkFreeDisk rejects an install root or data folder whose disk cannot hold what the job writes and the margin.
func (r *run) checkFreeDisk() error {
	settings := r.job.Settings
	bytesNeeded := settings.DiskMargin + r.programBytes()
	if r.backsUp() {
		bytesNeeded += r.server.size
	}
	for _, dir := range []string{r.layout.Root, r.layout.Kept()} {
		if bytesFree := freeBytes(dir); bytesFree < bytesNeeded {
			return fmt.Errorf("updater: %s has %d MB free and the switch needs %d MB for what it writes and %s, so free "+
				"some disk space first", dir, bytesFree>>20, (bytesNeeded+1<<20-1)>>20,
				settings.names.Key("UPDATE_DISK_MARGIN_MB"))
		}
	}
	return nil
}

// freeBytes returns the bytes the file system that holds dir has free for the user Gophenberg runs as, 0 unread.
func freeBytes(dir string) int64 {
	var stats syscall.Statfs_t
	_ = syscall.Statfs(dir, &stats)
	return int64(stats.Bavail * uint64(stats.Bsize))
}
