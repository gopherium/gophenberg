// SPDX-License-Identifier: Apache-2.0

package app

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"
	"github.com/gopherium/gouncer/avatar"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/sdk"
)

// schemaHeld reports whether the database at databaseURL holds the schema named name.
func schemaHeld(t *testing.T, databaseURL, name string) bool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening %s: %v", databaseURL, err)
	}
	defer pool.Close()
	var held bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regnamespace($1) IS NOT NULL", name).Scan(&held); err != nil {
		t.Fatalf("looking for the %s schema: %v", name, err)
	}
	return held
}

// idsOf returns the identifier of every plugin, in order.
func idsOf(plugins []sdk.Plugin) []string {
	ids := make([]string, 0, len(plugins))
	for _, plugin := range plugins {
		ids = append(ids, plugin.ID())
	}
	return ids
}

// handedKeeper returns the registration of a keeper plugin whose Register keeps what it is handed in handed.
func handedKeeper(handed *sdk.Deps) registrations {
	return listedAs("keeper", func(deps sdk.Deps) (sdk.Plugin, error) {
		*handed = deps
		return &keeper{deps: deps}, nil
	})
}

func TestOpenSiteWithPluginsRegistersEachPluginWithoutMigrating(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	var keeperDeps sdk.Deps

	siteStores, err := openSiteWithPlugins(
		siteConfig{databaseURL: databaseURL, fieldDepth: 4}, handedKeeper(&keeperDeps),
	)

	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want nil", err)
	}
	defer siteStores.close()
	if !slices.Contains(idsOf(siteStores.registered), "keeper") {
		t.Errorf("registered = %v, want the keeper plugin among them", idsOf(siteStores.registered))
	}
	if keeperDeps.DatabaseURL != databaseURL || keeperDeps.Content == nil {
		t.Errorf("plugins were handed %q and %v, want the address and a content reader", keeperDeps.DatabaseURL,
			keeperDeps.Content)
	}
	if keeperDeps.Settings == nil {
		t.Error("plugins were handed no settings reader, want one")
	}
	if keeperDeps.Accounts == nil {
		t.Error("plugins were handed no account reader, want one")
	}
	for _, schema := range []string{"auth", "core"} {
		if schemaHeld(t, databaseURL, schema) {
			t.Errorf("the %s schema exists after openSiteWithPlugins, want nothing migrated", schema)
		}
	}
}

func TestOpenSiteWithPluginsReadsTheAvatarSettingsWithTheirDefaults(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		env  map[string]string
		want avatar.Options
	}{
		"nothing set": {
			env:  map[string]string{},
			want: avatar.Options{Mode: avatar.ModeInitials, Default: avatar.DefaultMystery, Rating: avatar.RatingG},
		},
		"each set": {
			env: map[string]string{
				"GOPHENBERG_AVATARS": "gravatar", "GOPHENBERG_AVATAR_DEFAULT": "identicon", "GOPHENBERG_AVATAR_RATING": "PG",
			},
			want: avatar.Options{Mode: avatar.ModeGravatar, Default: avatar.DefaultIdenticon, Rating: avatar.RatingPG},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			siteStores, err := openSiteWithPlugins(siteConfig{
				databaseURL: unreachableDatabaseURL, fieldDepth: 4, getenv: testkit.Getenv(testCase.env),
			}, noPlugins)
			if err != nil {
				t.Fatalf("openSiteWithPlugins() error = %v, want nil", err)
			}
			defer siteStores.close()

			if siteStores.avatars != testCase.want {
				t.Errorf("avatars = %+v, want %+v", siteStores.avatars, testCase.want)
			}
		})
	}
}

func TestOpenSiteWithPluginsRejectsEachBadAvatarSetting(t *testing.T) {
	t.Parallel()

	for _, badSetting := range []struct{ name, value string }{
		{"GOPHENBERG_AVATARS", "photos"},
		{"GOPHENBERG_AVATAR_DEFAULT", "smiley"},
		{"GOPHENBERG_AVATAR_DEFAULT", "initials"},
		{"GOPHENBERG_AVATAR_RATING", "NC17"},
	} {
		t.Run(badSetting.name+"="+badSetting.value, func(t *testing.T) {
			t.Parallel()

			_, err := openSiteWithPlugins(siteConfig{
				databaseURL: unreachableDatabaseURL, fieldDepth: 4,
				getenv: testkit.Getenv(map[string]string{badSetting.name: badSetting.value}),
			}, noPlugins)

			if message := fmt.Sprint(err); !strings.Contains(message, badSetting.name) ||
				!strings.Contains(message, badSetting.value) {
				t.Errorf("openSiteWithPlugins() with %s=%q = %v, want an error naming the setting and its value",
					badSetting.name, badSetting.value, err)
			}
		})
	}
}

func TestOpenSiteWithPluginsReadsThePluginMigrationTimeoutWithItsTenMinuteDefault(t *testing.T) {
	t.Parallel()

	timeoutBySetting := map[string]time.Duration{"": 10 * time.Minute, "90s": 90 * time.Second, " 2h ": 2 * time.Hour}
	for value, wantTimeout := range timeoutBySetting {
		siteStores, err := openSiteWithPlugins(siteConfig{
			describe: true, fieldDepth: 4,
			getenv: testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT": value}),
		}, noPlugins)
		if err != nil {
			t.Fatalf("openSiteWithPlugins() with %q error = %v, want nil", value, err)
		}
		siteStores.close()

		if siteStores.pluginMigrationTimeout != wantTimeout {
			t.Errorf("GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT=%q gives the timeout %v, want %v", value,
				siteStores.pluginMigrationTimeout, wantTimeout)
		}
	}
}

func TestOpenSiteWithPluginsRejectsAPluginMigrationTimeoutThatIsNotADurationAboveZero(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"soon", "0s", "-1m"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			_, err := openSiteWithPlugins(siteConfig{
				describe: true, fieldDepth: 4,
				getenv: testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT": value}),
			}, noPlugins)

			if message := fmt.Sprint(err); !strings.Contains(message, "GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT") ||
				!strings.Contains(message, value) {
				t.Errorf("openSiteWithPlugins() with GOPHENBERG_PLUGIN_MIGRATION_TIMEOUT=%q = %v, want an error naming "+
					"the setting and its value", value, err)
			}
		})
	}
}

func TestOpenSiteWithPluginsInDescribeModeNeedsNoDatabaseSetting(t *testing.T) {
	t.Parallel()

	var keeperDeps sdk.Deps
	manifestSettings := map[string][]wire.Setting{"keeper": {{Key: "title", Type: settings.TypeText, Default: "Notes"}}}

	siteStores, err := openSiteWithPlugins(
		siteConfig{describe: true, fieldDepth: 4, settings: manifestSettings}, handedKeeper(&keeperDeps),
	)

	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want the plugins registered without a database setting", err)
	}
	defer siteStores.close()
	if !slices.Contains(idsOf(siteStores.registered), "keeper") {
		t.Errorf("registered = %v, want the keeper plugin among them", idsOf(siteStores.registered))
	}
	if keeperDeps.Settings == nil {
		t.Fatal("plugins were handed no settings reader, want one that is never nil")
	}
	title, items := keeperDeps.Settings.Text("title"), keeperDeps.Settings.Count("items")
	if title != "Notes" || items != 0 {
		t.Errorf("Settings reads title %q and items %d with no environment and no logger, want the default and 0",
			title, items)
	}
}

func TestOpenSiteWithPluginsLendsEachPluginTheSettingsItsManifestDeclares(t *testing.T) {
	t.Parallel()

	titleSettings := []wire.Setting{{Key: "title", Type: settings.TypeText, Default: "Untitled"}}
	var handedDeps, galleryDeps sdk.Deps
	plugins := slices.Concat(handing(&handedDeps), listedAs("gallery", func(deps sdk.Deps) (sdk.Plugin, error) {
		galleryDeps = deps
		return idle("gallery"), nil
	}))
	cfg := siteConfig{
		describe: true, fieldDepth: 4, settings: map[string][]wire.Setting{"handed": titleSettings, "gallery": titleSettings},
		getenv: testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_HANDED__TITLE": "Field Notes"}),
	}

	siteStores, err := openSiteWithPlugins(cfg, plugins)

	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want both plugins registered", err)
	}
	defer siteStores.close()
	if got := handedDeps.Settings.Text("title"); got != "Field Notes" {
		t.Errorf("the plugin handed reads title %q, want the Field Notes its variable holds", got)
	}
	if got := galleryDeps.Settings.Text("title"); got != "Untitled" {
		t.Errorf("the plugin gallery reads title %q, want its own default Untitled", got)
	}
}

func TestOpenSiteWithPluginsListsAPluginWhoseSettingsAreRejectedAsFailed(t *testing.T) {
	t.Parallel()

	var keeperDeps sdk.Deps
	cfg := siteConfig{
		describe: true, fieldDepth: 4,
		settings: map[string][]wire.Setting{"keeper": {{Key: "per_page", Type: settings.TypeCount, Default: "10"}}},
		getenv:   testkit.Getenv(map[string]string{"GOPHENBERG_PLUGIN_KEEPER__PER_PAGE": "banana"}),
	}

	siteStores, err := openSiteWithPlugins(cfg, handedKeeper(&keeperDeps))

	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want the other plugins registered", err)
	}
	defer siteStores.close()
	want := `pluginkit: keeper register: GOPHENBERG_PLUGIN_KEEPER__PER_PAGE: must be a whole number, got "banana"`
	if fmt.Sprint(siteStores.failed) != want {
		t.Errorf("failed = %v, want %q", siteStores.failed, want)
	}
	if ids := idsOf(siteStores.registered); slices.Contains(ids, "keeper") || keeperDeps.Settings != nil {
		t.Errorf("registered %v and handed %+v, want the keeper plugin never registered", ids, keeperDeps)
	}
}

func TestOpenSiteWithPluginsReadsNoSavedValue(t *testing.T) {
	t.Parallel()

	cfg := siteConfig{
		databaseURL: databaseURLWithSavedItems(t, "12"), fieldDepth: 4,
		settings: map[string][]wire.Setting{"feed": {{Key: "items", Type: settings.TypeCount, Default: "20"}}},
	}
	items := 0
	plugins := listedAs("feed", func(deps sdk.Deps) (sdk.Plugin, error) {
		items = deps.Settings.Count("items")
		return idle("feed"), nil
	})

	siteStores, err := openSiteWithPlugins(cfg, plugins)

	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want the feed registered", err)
	}
	defer siteStores.close()
	if items != 20 {
		t.Errorf("the feed's Register read items as %d, want the default 20, since a plugin command reads no saved value",
			items)
	}
}

func TestCheckedSwapsTheRegisterOfARejectedPluginAlone(t *testing.T) {
	t.Parallel()

	built := site{pluginSettings: pluginsettings.New(map[string][]wire.Setting{
		"notes": {{Key: "per_page", Type: settings.TypeCount}}, "gallery": nil,
	}, testkit.Getenv(nil), nil)}
	plugins := listOf(idle("notes"), idle("gallery"))

	held := built.checked(plugins)

	_, rejected := held[0].Register(sdk.Deps{})
	if want := built.pluginSettings.Rejection("notes"); rejected == nil || !errors.Is(rejected, want) {
		t.Errorf("the Register of notes = %v, want its rejection %v", rejected, want)
	}
	if kept, err := held[1].Register(sdk.Deps{}); kept != idle("gallery") || err != nil {
		t.Errorf("the Register of gallery = %v, %v, want the plugin it registers", kept, err)
	}
	if kept, err := plugins[0].Register(sdk.Deps{}); kept != idle("notes") || err != nil {
		t.Errorf("the compiled Register of notes = %v, %v, want it left as it was", kept, err)
	}
}

func TestPluginsAreLentNoDatabaseAddressOnSQLite(t *testing.T) {
	t.Parallel()

	deps := pluginDeps(siteConfig{databaseURL: sqliteAddress}, site{pluginShare: &pluginShare{isSQLite: true}}, nil)

	if deps.DatabaseURL != "" {
		t.Errorf("DatabaseURL = %q, want no address lent on a SQLite database", deps.DatabaseURL)
	}
}

// sqliteSiteOver returns a site on a SQLite file through db, with a plugin share not opened yet.
func sqliteSiteOver(db *sql.DB) site {
	return site{
		sqliteDB: db, pluginShare: &pluginShare{isSQLite: true}, roles: goncierge.New(), defaultRole: role.Member,
		shareSettings: shareSettings{conns: 4, reserve: 2, queryTimeout: time.Second, txTimeout: time.Second},
	}
}

func TestReadyOpensThePluginShareOverTheSQLiteHandle(t *testing.T) {
	t.Parallel()

	siteStores := sqliteSiteOver(openSQLiteFile(t, emptySQLiteFile(t)))

	err := siteStores.ready()

	if share := siteStores.pluginShare.share.Load(); err != nil || share == nil || share.Engine() != dbkit.SQLite {
		t.Errorf("ready() = %v with share %v, want nil and a share opened on SQLite", err, share)
	}
}

func TestReadyLeavesThePluginShareUnopenedWithNoDatabaseHandle(t *testing.T) {
	t.Parallel()

	siteStores := sqliteSiteOver(nil)

	err := siteStores.ready()

	if err != nil || siteStores.pluginShare.share.Load() != nil {
		t.Errorf("ready() = %v with share %v, want nil and the share left unopened while describing", err,
			siteStores.pluginShare.share.Load())
	}
}

func TestServerConfigCarriesEveryValueOfTheSiteAndTheSettings(t *testing.T) {
	t.Parallel()

	getenv := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":              unreachableDatabaseURL,
		"GOPHENBERG_SITE_TITLE":                "Field Notes",
		"GOPHENBERG_THEME_PROXY_TIMEOUT":       "7s",
		"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB": "64",
		"GOPHENBERG_UPLOAD_TIMEOUT":            "9m",
		"GOPHENBERG_CACHE_ASSET_MAX_AGE":       "2h",
		"GOPHENBERG_AVATARS":                   "off",
		"GOPHENBERG_UPDATES_SCREEN_CHECK_AGE":  "90s",
	})
	settings, err := loadRunConfig(getenv)
	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	siteStores, err := openSiteWithPlugins(siteConfigOf(settings, getenv), noPlugins)
	if err != nil {
		t.Fatalf("openSiteWithPlugins() error = %v, want nil", err)
	}
	defer siteStores.close()

	cfg := configOver(settings, siteStores)

	if cfg.Registry != siteStores.registry || cfg.Users != siteStores.users || cfg.Content != siteStores.content ||
		cfg.Types != siteStores.types || cfg.Settings != siteStores.settings || cfg.Readers != siteStores.readers {
		t.Error("serverConfig() serves other stores or another registry than the ones openSiteWithPlugins built")
	}
	if cfg.Roles != siteStores.roles {
		t.Error("serverConfig() serves other roles than the ones openSiteWithPlugins declared")
	}
	if cfg.PluginSettings != siteStores.pluginSettings {
		t.Error("serverConfig() hands the server other plugin settings than the ones openSiteWithPlugins built")
	}
	if cfg.PluginSettingsStore == nil || cfg.PluginSettingsStore != siteStores.pluginSettingsStore {
		t.Error("serverConfig() hands the server no plugin settings store, or another than openSiteWithPlugins opened")
	}
	if cfg.Avatars != siteStores.avatars || cfg.Avatars.Mode != avatar.ModeOff {
		t.Errorf("Avatars = %+v, want the %+v openSiteWithPlugins read from the settings", cfg.Avatars, siteStores.avatars)
	}
	if cfg.Cache != cachePolicyFrom(settings) || cfg.Cache.AssetMaxAge != 2*time.Hour {
		t.Errorf("Cache = %+v, want the windows the settings name", cfg.Cache)
	}
	if cfg.Updates == nil || cfg.UpdatesCheckAge != 90*time.Second {
		t.Errorf("Updates = %v and UpdatesCheckAge = %v, want the site's checks and 1m30s", cfg.Updates,
			cfg.UpdatesCheckAge)
	}
	if cfg.ThemeTimeout != 7*time.Second || cfg.DefinitionsImportCap != 64<<10 ||
		cfg.UploadTimeout != 9*time.Minute || cfg.SiteTitle != "Field Notes" {
		t.Errorf("ThemeTimeout %v, DefinitionsImportCap %d, UploadTimeout %v, SiteTitle %q, want 7s, %d, 9m0s and %q",
			cfg.ThemeTimeout, cfg.DefinitionsImportCap, cfg.UploadTimeout, cfg.SiteTitle, 64<<10, "Field Notes")
	}
}
