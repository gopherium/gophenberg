// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/mediahost"
	"github.com/gopherium/gophenberg/internal/server"
)

// distinctTimingsConfig returns a run config carrying distinct timings the wiring must carry through.
func distinctTimingsConfig() runConfig {
	return runConfig{
		nodeBin:            "/usr/bin/node",
		listening:          gonsole.Listening{Address: "localhost:9999"},
		mediaDir:           "/srv/media",
		themeReadyTimeout:  45 * time.Second,
		themeBackoff:       250 * time.Millisecond,
		themeMaxBackoff:    time.Minute,
		themeStopGrace:     5 * time.Second,
		themeProxyTimeout:  20 * time.Second,
		themeStartAttempts: 9,
		mediaUploadCap:     64 << 20,
		fieldDepth:         7,

		backupDownloadWriteTimeout: 90 * time.Second,

		mediaConcurrentImages: 3,
		mediaMaxPixels:        24_000_000,

		cacheAssetMaxAge:                 2 * time.Hour,
		cacheMediaMaxAge:                 90 * time.Second,
		cacheContentSharedMaxAge:         30 * time.Second,
		cacheContentStaleWhileRevalidate: 10 * time.Minute,
		cacheAdminAssetMaxAge:            720 * time.Hour,

		timeouts: gonsole.Timeouts{
			ReadHeader: 4 * time.Second, Read: 40 * time.Second, Idle: 90 * time.Second,
			Grace: 4 * time.Minute, CancelGrace: 15 * time.Second, StopGrace: 20 * time.Second,
		},

		lists: server.ListSettings{
			PageSizes: []int{5, 15, 45}, PageSize: 15, PickerPageSize: 45, PageCap: 60,
			ToastDuration: 2500 * time.Millisecond, ToastActionDuration: 8 * time.Second, FormatLocale: "en-GB",
		},

		updates: updateSettings{
			screenAge: 3 * time.Minute,
			screen:    server.UpdatesScreen{ProgressInterval: 1500 * time.Millisecond, RestartWait: 7 * time.Minute},
		},
	}
}

// quietInvites is an invitation sender the wiring must hand over.
type quietInvites struct{}

// SendInvite delivers nothing.
func (quietInvites) SendInvite(context.Context, string, string, string) error { return nil }

func TestServerConfigCarriesTheInvitationSenderAndTheLinkLifetime(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()
	settings.inviteSender, settings.inviteTTL = quietInvites{}, 48*time.Hour

	serverConfig := configOver(settings, site{})

	if serverConfig.InviteSender != (quietInvites{}) || serverConfig.InviteTTL != 48*time.Hour {
		t.Errorf("InviteSender = %v and InviteTTL = %v, want the sender and 48h", serverConfig.InviteSender,
			serverConfig.InviteTTL)
	}
}

func TestServerConfigCarriesTheUpdatesScreenSettingsTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	serverConfig := configOver(settings, site{})

	if serverConfig.UpdatesScreen != settings.updates.screen ||
		serverConfig.UpdatesCheckAge != settings.updates.screenAge {
		t.Errorf("UpdatesScreen = %+v and UpdatesCheckAge = %v, want %+v and %v", serverConfig.UpdatesScreen,
			serverConfig.UpdatesCheckAge, settings.updates.screen, settings.updates.screenAge)
	}
}

func TestServerConfigCarriesTheBackupsFolderOfASQLiteSite(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()
	settings.backups.request.Folder = "/srv/site.db.backups"

	serverConfig := configOver(settings, site{})

	if folder := string(serverConfig.SQLiteBackupFolder); folder != "/srv/site.db.backups" {
		t.Errorf("SQLiteBackupFolder = %q, want /srv/site.db.backups, the folder the backups of the file go to", folder)
	}
}

func TestServerConfigNamesNoBackupsFolderOnPostgreSQL(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
		"GOPHENBERG_INSTALL_ROOT": "/srv/gophenberg",
	}))
	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}

	serverConfig := configOver(settings, site{})

	if folder := string(serverConfig.SQLiteBackupFolder); folder != "" {
		t.Errorf("SQLiteBackupFolder = %q on PostgreSQL, want none, so the backup routes answer 404", folder)
	}
}

func TestServerConfigCarriesTheBackupDownloadWriteTimeout(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	serverConfig := configOver(settings, site{})

	if serverConfig.BackupDownloadWriteTimeout != settings.backupDownloadWriteTimeout {
		t.Errorf("BackupDownloadWriteTimeout = %v, want %v, the timeout the environment named",
			serverConfig.BackupDownloadWriteTimeout, settings.backupDownloadWriteTimeout)
	}
}

func TestServerConfigCarriesTheListSettingsTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	serverConfig := configOver(settings, site{})

	if !reflect.DeepEqual(serverConfig.Lists, settings.lists) {
		t.Errorf("Lists = %+v, want %+v", serverConfig.Lists, settings.lists)
	}
}

func TestHTTPServerCarriesEveryTimeoutTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	httpServer := httpServerFrom(settings, http.NotFoundHandler())

	for name, timeout := range map[string]struct {
		value time.Duration
		want  time.Duration
	}{
		"ReadHeaderTimeout": {httpServer.ReadHeaderTimeout, settings.timeouts.ReadHeader},
		"ReadTimeout":       {httpServer.ReadTimeout, settings.timeouts.Read},
		"IdleTimeout":       {httpServer.IdleTimeout, settings.timeouts.Idle},
	} {
		if timeout.value != timeout.want {
			t.Errorf("%s = %v, want %v", name, timeout.value, timeout.want)
		}
	}
	if httpServer.Addr != settings.listening.Address {
		t.Errorf("Addr = %q, want %q", httpServer.Addr, settings.listening.Address)
	}
	if httpServer.Handler == nil {
		t.Error("Handler = nil, want the site's handler served")
	}
}

func TestSupervisionCarriesEveryTimingTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	supervisorConfig := supervisionFrom(settings, testLogger(io.Discard))

	for name, timing := range map[string]struct {
		value time.Duration
		want  time.Duration
	}{
		"ReadyTimeout": {supervisorConfig.ReadyTimeout, settings.themeReadyTimeout},
		"Backoff":      {supervisorConfig.Backoff, settings.themeBackoff},
		"MaxBackoff":   {supervisorConfig.MaxBackoff, settings.themeMaxBackoff},
		"StopGrace":    {supervisorConfig.StopGrace, settings.themeStopGrace},
	} {
		if timing.value != timing.want {
			t.Errorf("%s = %v, want %v", name, timing.value, timing.want)
		}
	}
	if supervisorConfig.MaxAttempts != settings.themeStartAttempts {
		t.Errorf("MaxAttempts = %d, want %d", supervisorConfig.MaxAttempts, settings.themeStartAttempts)
	}
	if supervisorConfig.NodeBin != settings.nodeBin || supervisorConfig.APIAddr != settings.listening.Address {
		t.Errorf("NodeBin = %q APIAddr = %q, want the run config's own", supervisorConfig.NodeBin, supervisorConfig.APIAddr)
	}
	if supervisorConfig.Logger == nil {
		t.Error("Logger = nil, want the run logger carried")
	}
}

func TestMediaConfigCarriesTheUploadCapTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	mediaConfig := mediaConfigFrom(settings, nil)

	if mediaConfig.MaxSize != settings.mediaUploadCap {
		t.Errorf("MaxSize = %d, want %d", mediaConfig.MaxSize, settings.mediaUploadCap)
	}
	if mediaConfig.Dir != settings.mediaDir {
		t.Errorf("Dir = %q, want %q", mediaConfig.Dir, settings.mediaDir)
	}
}

func TestMediaConfigCarriesTheImageLimitTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	mediaConfig := mediaConfigFrom(settings, nil)

	if mediaConfig.ConcurrentImages != settings.mediaConcurrentImages {
		t.Errorf("ConcurrentImages = %d, want %d", mediaConfig.ConcurrentImages, settings.mediaConcurrentImages)
	}
}

func TestMediaConfigCarriesThePixelBudgetTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	mediaConfig := mediaConfigFrom(settings, nil)

	if mediaConfig.MaxPixels != settings.mediaMaxPixels {
		t.Errorf("MaxPixels = %d, want %d", mediaConfig.MaxPixels, settings.mediaMaxPixels)
	}
}

func TestRegistryFromCarriesTheFieldDepthTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	registry := registryFrom(settings.fieldDepth, nil)

	if registry.FieldDepth() != settings.fieldDepth {
		t.Errorf("FieldDepth() = %d, want %d", registry.FieldDepth(), settings.fieldDepth)
	}
}

// standingSettings answers nothing, standing in for the store the library reads.
type standingSettings struct{}

// Lookup answers no stored value.
func (standingSettings) Lookup(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func TestMediaConfigCarriesTheSettingsTheLibraryReads(t *testing.T) {
	t.Parallel()

	store := standingSettings{}

	mediaConfig := mediaConfigFrom(distinctTimingsConfig(), store)

	if mediaConfig.Settings != mediahost.Settings(store) {
		t.Errorf("Settings = %v, want the store the library reads", mediaConfig.Settings)
	}
}
