// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/wire"
	"github.com/gopherium/gouncer/authkit"
	"github.com/gopherium/gouncer/authkit/ratelimit"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/contentbridge"
	"github.com/gopherium/gophenberg/internal/contentchanges"
	"github.com/gopherium/gophenberg/internal/mediahost"
	"github.com/gopherium/gophenberg/internal/pluginhooks"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/internal/webui"
)

// binary is what a gophenberg binary is built with: its plugins, their manifest index, its stamp and its build name.
type binary struct {
	plugins   registrations
	index     []byte
	stamp     string
	buildName string
}

// serveSite serves thisBinary's site until ctx ends, serving fails or an update switched, on SQLite via openHandle.
func serveSite(
	ctx context.Context, getenv func(string) string, stderr io.Writer, thisBinary binary,
	openHandle func(context.Context) (*sql.DB, error),
) error {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	index, err := indexOf(thisBinary.index)
	if err != nil {
		return err
	}
	settings, guard, err := startRun(getenv, logger, thisBinary.buildName)
	if err != nil {
		return err
	}
	logMailRelay(logger, settings.mail)
	sqliteDB, err := sqliteHandle(ctx, settings.databaseURL, openHandle)
	if err != nil {
		return err
	}

	siteCfg := siteConfigOf(settings, getenv)
	siteCfg.settings, siteCfg.pluginEngines = index.settings, index.engines
	siteCfg.logger, siteCfg.handle = logger, sqliteDB
	siteStores, err := openSite(siteCfg)
	if err != nil {
		return err
	}
	defer siteStores.close()
	siteBoot := boot{
		settings: settings, guard: guard, siteStores: siteStores, logger: logger, stamp: thisBinary.stamp,
		buildName: thisBinary.buildName, manifestHooks: index.hooks, manifests: index.manifests, env: settingsEnv(getenv),
	}
	serveCtx, restart := context.WithCancelCause(ctx)
	defer restart(nil)
	siteBoot.admin = siteBoot.updatesFromAdmin(serveCtx, restart, siteBoot.env)
	if err := siteBoot.reachDatabaseAndLoadPluginSettings(ctx); err != nil {
		return siteBoot.stopped(ctx, err)
	}

	updateAndBackupJobs := slices.Concat(
		updateJobs(settings.updates, siteBoot.updates()), backupJobs(settings.backups, sqliteDB, logger),
	)
	jobs := cronOf(settings.cron, siteStores, logger, updateAndBackupJobs...)

	startOutcome, err := siteBoot.startPlugins(ctx, thisBinary.plugins)
	siteBoot.host = startOutcome.host
	if err != nil {
		return errors.Join(siteBoot.stopped(ctx, err), siteBoot.stopPlugins(ctx))
	}

	themes, stopTheme, err := startTheme(ctx, settings, siteStores.settings, logger)
	if err != nil {
		return errors.Join(err, siteBoot.stopPlugins(ctx))
	}
	defer stopTheme()

	serverCfg := siteBoot.serverConfig(startOutcome)
	serverCfg.Theme, serverCfg.Themes = themes.Holder(), themes
	serverCfg.Cron, serverCfg.CronSecret, serverCfg.CronOnVisits = jobs.runs, settings.cron.secret, settings.cron.onVisits
	siteBoot.setMedia(ctx, &serverCfg)

	srv := jobs.serverOf(settings, server.NewServer(serverCfg))
	return siteBoot.admin.endServeRun(guard.Serve(serveCtx, srv, themes.CheckChoice, func(ctx context.Context) error {
		stop := jobs.stop(siteBoot.host, settings.timeouts.StopGrace)
		return gonsole.ServeListening(ctx, srv, settings.timeouts, settings.listening, stop, logger)
	}))
}

// startRun reads the server settings, logs the runtime limits, then counts this start of the build called buildName.
func startRun(
	getenv func(string) string, logger *slog.Logger, buildName string,
) (runConfig, *updater.Guard, error) {
	settings, err := loadRunConfig(getenv)
	if err != nil {
		return runConfig{}, nil, err
	}
	if settings.inviteSender, err = inviteSenderFrom(settings, logger); err != nil {
		return runConfig{}, nil, err
	}
	limits, _ := settingsEnv(getenv).RuntimeLimits()
	logRuntimeLimits(logger, limits, runtime.GOMAXPROCS(0), debug.SetMemoryLimit(-1))
	if err := settings.install.Layout().MakeData(); err != nil {
		return runConfig{}, nil, err
	}
	guard, err := updater.Start(settings.install, buildName, logger)
	return settings, guard, err
}

// boot is one start: settings, guard, stores, plugins, logger, stamp, build name, admin updates, hooks and manifests.
type boot struct {
	settings      runConfig
	env           gonsole.Env
	guard         *updater.Guard
	siteStores    site
	host          *pluginkit.Host
	logger        *slog.Logger
	stamp         string
	buildName     string
	admin         *adminUpdates
	manifestHooks listedHooks
	manifests     []wire.Manifest
}

// updates returns the checks for a newer Gophenberg, the install of the site and the updates administrators start.
func (b boot) updates() siteUpdates {
	updates := siteUpdatesOf(b.settings, b.siteStores, b.stamp)
	updates.admin = b.admin
	updates.isUpdateRunning = updateRunningCheck(b.admin, b.admin.job.DB)
	return updates
}

// updatesFromAdmin returns what runs the updates administrators start on serveCtx, with no update job on SQLite.
func (b boot) updatesFromAdmin(
	serveCtx context.Context, restart context.CancelCauseFunc, env gonsole.Env,
) *adminUpdates {
	admin := &adminUpdates{
		byHandReason: byHandReasonOf(b.settings.databaseURL), env: env, serveCtx: serveCtx, restart: restart,
		logger: b.logger,
	}
	if b.siteStores.pgHandle != nil {
		admin.job = updater.Job{
			Settings: b.settings.install, Check: b.settings.updates.config(0), Store: b.siteStores.settings,
			DB: b.siteStores.pgHandle.DB, DatabaseURL: b.settings.databaseURL, Stamp: b.stamp, RunningBuild: b.buildName,
		}
	}
	return admin
}

// reachDatabase migrates a SQLite file, else waits for the database, marks it reached, checks the role and migrates it.
func (b boot) reachDatabase(ctx context.Context) error {
	if b.siteStores.sqliteDB != nil {
		return b.reachSQLite(ctx)
	}
	if err := b.settings.databaseWait.await(ctx, b.siteStores.pgHandle.Pool.Ping, b.logger); err != nil {
		return err
	}
	if err := b.guard.MarkDatabaseReached(); err != nil {
		return err
	}
	return prepareDatabase(ctx, b.settings, b.siteStores, b.logger)
}

// reachDatabaseAndLoadPluginSettings reaches the database, then loads the plugin settings an administrator saved.
func (b boot) reachDatabaseAndLoadPluginSettings(ctx context.Context) error {
	if err := b.reachDatabase(ctx); err != nil {
		return err
	}
	return b.siteStores.pluginSettings.Load(ctx, b.siteStores.pluginSettingsStore)
}

// stopped returns nil and logs the stop when err is the end of ctx, and err otherwise.
func (b boot) stopped(ctx context.Context, err error) error {
	if !errors.Is(err, ctx.Err()) {
		return err
	}
	b.logger.Info("shutting down")
	return nil
}

// stopPlugins stops the plugins of the start within their stop grace, whether or not ctx has ended.
func (b boot) stopPlugins(ctx context.Context) error {
	return stopPlugins(ctx, b.host, b.settings.timeouts.StopGrace)
}

// setMedia sets on cfg the media library, its store and its files while the settings name a media folder.
func (b boot) setMedia(ctx context.Context, cfg *server.Config) {
	if b.settings.mediaDir == "" {
		return
	}
	cfg.Media = recoveredLibrary(ctx, mediaConfigFrom(b.settings, b.siteStores.settings), b.siteStores.saved, b.logger)
	cfg.MediaStore = b.siteStores.library
	cfg.MediaFiles = os.DirFS(b.settings.mediaDir)
}

// serverConfig returns the server settings over the stores, the started plugins' routes and their types, theme aside.
func (b boot) serverConfig(startOutcome pluginStart) server.Config {
	settings, siteStores := b.settings, b.siteStores
	cfg := server.Config{
		Users:             siteStores.users,
		Content:           siteStores.content,
		Types:             siteStores.types,
		Registry:          siteStores.registry,
		Plugins:           startOutcome.routes,
		PluginPublicPaths: startOutcome.publicPaths,
		PluginHead:        startOutcome.hooks,
		InstalledPlugins:  installedPlugins{manifests: b.manifests, records: siteStores.pluginRecords},
		ContentChanges:    b.contentChanges(startOutcome.hooks),
		Version:           version.Version(),
		TrustedProxies:    settings.trustedProxies,
		PublicURL:         settings.publicURL,
		Logger:            b.logger,
		SiteTitle:         settings.siteTitle,
		Settings:          siteStores.settings,
		Readers:           siteStores.readers,
		Cache:             cachePolicyFrom(settings),
		ThemeTimeout:      settings.themeProxyTimeout,

		DefinitionsImportCap: settings.definitionsImportCap,
		UploadTimeout:        settings.uploadTimeout,
		Declarations:         startOutcome.walked,
		PluginSettings:       siteStores.pluginSettings,
		PluginSettingsStore:  siteStores.pluginSettingsStore,
		Lists:                settings.lists,
		Roles:                siteStores.roles,
		DefaultRole:          siteStores.defaultRole,
		Avatars:              siteStores.avatars,
		Updates:              b.updates(),
		UpdatesCheckAge:      settings.updates.screenAge,
		UpdatesScreen:        settings.updates.screen,
		InviteSender:         settings.inviteSender,
		InviteTTL:            settings.inviteTTL,

		SQLiteBackupFolder:         backupfiles.Folder(settings.backups.request.Folder),
		BackupDownloadWriteTimeout: settings.backupDownloadWriteTimeout,
	}
	cfg.Web = webui.FS()
	if settings.webDir != "" {
		cfg.Web = os.DirFS(settings.webDir)
	}
	return cfg
}

// contentChanges returns what tells the started plugins of hooks about each saved write that changes what visitors see.
func (b boot) contentChanges(hooks *pluginhooks.Set) *contentchanges.Notifier {
	siteStores := b.siteStores
	return contentchanges.New(contentchanges.Settings{
		Listeners: hooks,
		Shaper:    contentbridge.NewShaper(siteStores.content, siteStores.registry, siteStores.library, siteStores.settings),
		Types:     siteStores.registry,
		Items:     siteStores.content,
		Budget:    b.settings.pluginHookSaveBudget,
		Logger:    b.logger,
	})
}

// runConfig carries the environment-derived settings of the server.
type runConfig struct {
	databaseURL    string
	listening      gonsole.Listening
	webDir         string
	siteTitle      string
	trustedProxies []string
	publicURL      *url.URL
	themesDir      string
	theme          string
	nodeBin        string
	mediaDir       string

	themeReadyTimeout  time.Duration
	themeBackoff       time.Duration
	themeMaxBackoff    time.Duration
	themeStopGrace     time.Duration
	themeProxyTimeout  time.Duration
	themeStartAttempts int
	mediaUploadCap     int64
	uploadTimeout      time.Duration
	pluginStartBudget  time.Duration
	pluginHookBudget   time.Duration

	backupDownloadWriteTimeout time.Duration

	pluginHookSaveBudget time.Duration

	pluginHookTimedFirings int

	mediaConcurrentImages int
	mediaMaxPixels        int

	definitionsImportCap int64
	fieldDepth           int

	cacheAssetMaxAge                 time.Duration
	cacheMediaMaxAge                 time.Duration
	cacheContentSharedMaxAge         time.Duration
	cacheContentStaleWhileRevalidate time.Duration
	cacheAdminAssetMaxAge            time.Duration

	timeouts gonsole.Timeouts

	lists server.ListSettings

	cron cronSettings

	superuser superuserPolicy

	databaseWait databaseWait

	updates updateSettings

	install updater.Settings

	backups backupSchedule

	mail         mailSettings
	inviteTTL    time.Duration
	inviteSender authkit.InviteSender
}

// timeoutDefaults are the HTTP timeouts and shutdown graces a site runs under when its environment names none.
var timeoutDefaults = gonsole.Timeouts{
	ReadHeader: 10 * time.Second, Read: 30 * time.Second, Idle: 120 * time.Second,
	Grace: 10 * time.Second, CancelGrace: 5 * time.Second, StopGrace: 5 * time.Second,
}

// settingsPrefix starts the name of every setting the program reads.
const settingsPrefix = "GOPHENBERG_"

// settingsEnv returns the reader of the settings under the program prefix.
func settingsEnv(getenv func(string) string) gonsole.Env {
	return gonsole.Env{Prefix: settingsPrefix, Getenv: getenv}
}

// httpServerFrom returns the HTTP server for the handler at the address and under the timeouts the settings name.
func httpServerFrom(settings runConfig, handler http.Handler) *http.Server {
	return gonsole.NewServer(settings.listening.Address, handler, settings.timeouts)
}

// stopPlugins stops the plugin host within the grace, whether or not ctx has ended.
func stopPlugins(ctx context.Context, host *pluginkit.Host, grace time.Duration) error {
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	return host.Stop(stopping)
}

// cacheWindowsFrom reads how long each kind of public answer may be kept.
func cacheWindowsFrom(env gonsole.Env, held *runConfig) error {
	for _, asked := range []struct {
		name     string
		fallback time.Duration
		into     *time.Duration
	}{
		{"CACHE_ASSET_MAX_AGE", server.DefaultAssetCacheMaxAge, &held.cacheAssetMaxAge},
		{"CACHE_MEDIA_MAX_AGE", server.DefaultMediaCacheMaxAge, &held.cacheMediaMaxAge},
		{"CACHE_CONTENT_SHARED_MAX_AGE", server.DefaultContentSharedMaxAge, &held.cacheContentSharedMaxAge},
		{"CACHE_CONTENT_STALE_WHILE_REVALIDATE", server.DefaultContentStaleWhileRevalidate,
			&held.cacheContentStaleWhileRevalidate},
		{"CACHE_ADMIN_ASSET_MAX_AGE", server.DefaultAdminAssetCacheMaxAge, &held.cacheAdminAssetMaxAge},
	} {
		stood, err := standingSeconds(env, asked.name, asked.fallback)
		if err != nil {
			return err
		}
		*asked.into = stood
	}
	return nil
}

// standingSeconds returns the whole seconds the setting names, or the fallback when it names none.
func standingSeconds(env gonsole.Env, name string, fallback time.Duration) (time.Duration, error) {
	stood, err := env.Duration(name, fallback)
	if err != nil {
		return 0, err
	}
	if stood%time.Second != 0 {
		return 0, fmt.Errorf("%s: must be whole seconds like 1h or 90s, got %q", env.Key(name), env.Value(name))
	}
	return stood, nil
}

// cachePolicyFrom returns how long each kind of public answer may be kept.
func cachePolicyFrom(settings runConfig) server.CachePolicy {
	return server.CachePolicy{
		AssetMaxAge:                 settings.cacheAssetMaxAge,
		MediaMaxAge:                 settings.cacheMediaMaxAge,
		ContentSharedMaxAge:         settings.cacheContentSharedMaxAge,
		ContentStaleWhileRevalidate: settings.cacheContentStaleWhileRevalidate,
		AdminAssetMaxAge:            settings.cacheAdminAssetMaxAge,
	}
}

// timingsFrom reads the durations, the attempt count, the caps and the image limit the environment names.
func timingsFrom(env gonsole.Env) (runConfig, error) {
	timings := runConfig{}
	for _, timing := range []struct {
		name     string
		fallback time.Duration
		field    *time.Duration
	}{
		{"THEME_READY_TIMEOUT", 30 * time.Second, &timings.themeReadyTimeout},
		{"THEME_BACKOFF", 500 * time.Millisecond, &timings.themeBackoff},
		{"THEME_MAX_BACKOFF", 30 * time.Second, &timings.themeMaxBackoff},
		{"THEME_STOP_GRACE", 3 * time.Second, &timings.themeStopGrace},
		{"THEME_PROXY_TIMEOUT", 10 * time.Second, &timings.themeProxyTimeout},
		{"UPLOAD_TIMEOUT", server.DefaultUploadTimeout, &timings.uploadTimeout},
		{"BACKUP_DOWNLOAD_WRITE_TIMEOUT", server.DefaultBackupDownloadWriteTimeout, &timings.backupDownloadWriteTimeout},
		{"PLUGIN_START_BUDGET", 10 * time.Millisecond, &timings.pluginStartBudget},
		{"PLUGIN_HOOK_BUDGET", 2 * time.Millisecond, &timings.pluginHookBudget},
		{"PLUGIN_HOOK_SAVE_BUDGET", 50 * time.Millisecond, &timings.pluginHookSaveBudget},
	} {
		duration, err := env.Duration(timing.name, timing.fallback)
		if err != nil {
			return runConfig{}, err
		}
		*timing.field = duration
	}
	if timings.themeMaxBackoff < timings.themeBackoff {
		return runConfig{}, fmt.Errorf(
			"GOPHENBERG_THEME_MAX_BACKOFF: must stand at or above GOPHENBERG_THEME_BACKOFF, got %v", timings.themeMaxBackoff)
	}
	if err := countsFrom(env, &timings); err != nil {
		return runConfig{}, err
	}
	if err := mediaLimitsFrom(env, &timings); err != nil {
		return runConfig{}, err
	}
	if err := cacheWindowsFrom(env, &timings); err != nil {
		return runConfig{}, err
	}
	return timings, nil
}

// countsFrom reads the theme's start attempts, the plugin hooks' timed firings and the definitions import cap.
func countsFrom(env gonsole.Env, held *runConfig) error {
	attempts, err := env.Count("THEME_START_ATTEMPTS", 5, gonsole.AtMost(maxStartAttempts))
	if err != nil {
		return err
	}
	firings, err := env.Count("PLUGIN_HOOK_TIMED_FIRINGS", 20, gonsole.AtMost(maxHookTimedFirings))
	if err != nil {
		return err
	}
	importCap, err := env.Count("DEFINITIONS_IMPORT_CAP_KB", int(server.DefaultDefinitionsImportCap>>10),
		gonsole.AtMost(server.MaxDefinitionsImportCap>>10))
	if err != nil {
		return err
	}
	held.themeStartAttempts, held.pluginHookTimedFirings = attempts, firings
	held.definitionsImportCap = int64(importCap) << 10
	return nil
}

// maxUploadCapMB is the most megabytes an upload cap may name and still be held in bytes.
const maxUploadCapMB int64 = math.MaxInt64 >> 20

// megapixel is the pixels in one megapixel.
const megapixel = 1_000_000

// maxMegapixels is the most megapixels a pixel budget may name and still be held in pixels.
const maxMegapixels = math.MaxInt / megapixel

// mediaLimitsFrom reads the upload cap, how many images decode at once and the pixel budget into held.
func mediaLimitsFrom(env gonsole.Env, held *runConfig) error {
	uploadCap, err := env.Count("MEDIA_UPLOAD_CAP_MB", 128, gonsole.AtMost(maxUploadCapMB))
	if err != nil {
		return err
	}
	images, err := env.Count("MEDIA_CONCURRENT_IMAGES", mediahost.DefaultConcurrentImages,
		gonsole.AtMost(mediahost.MaxConcurrentImages))
	if err != nil {
		return err
	}
	megapixels, err := env.Count("MEDIA_MAX_MEGAPIXELS", mediahost.DefaultMaxPixels/megapixel,
		gonsole.AtMost(maxMegapixels))
	if err != nil {
		return err
	}
	held.mediaUploadCap, held.mediaConcurrentImages = int64(uploadCap)<<20, images
	held.mediaMaxPixels = megapixels * megapixel
	return nil
}

// mediaConfigFrom returns the media library settings the environment named and the site chose.
func mediaConfigFrom(settings runConfig, store mediahost.Settings) mediahost.Config {
	return mediahost.Config{
		Dir: settings.mediaDir, MaxSize: settings.mediaUploadCap, Settings: store,
		ConcurrentImages: settings.mediaConcurrentImages, MaxPixels: settings.mediaMaxPixels,
	}
}

// recoveredLibrary returns the media library once it deletes the files of the uploads a stop left unsaved.
func recoveredLibrary(
	ctx context.Context, cfg mediahost.Config, saved mediahost.Saved, logger *slog.Logger,
) *mediahost.Library {
	library := mediahost.New(cfg)
	deleted, err := library.Recover(ctx, time.Now(), saved)
	for _, file := range deleted {
		logger.Info("unsaved upload deleted", "file", file)
	}
	if err != nil {
		logger.Warn("unsaved uploads kept for the next start", "error", err)
	}
	return library
}

// maxStartAttempts is how many times a theme that will not start may be tried again.
const maxStartAttempts = 1000

// maxHookTimedFirings is how many firings after an overrun a plugin hook may time.
const maxHookTimedFirings = 1000

// maxFieldDepth is the most containers a site may let a field stand inside.
const maxFieldDepth = 1000

// fieldDepthFrom returns how many containers a field may stand inside, as the environment names it.
func fieldDepthFrom(getenv func(string) string) (int, error) {
	return settingsEnv(getenv).Count("FIELD_DEPTH", content.DefaultFieldDepth, gonsole.AtMost(maxFieldDepth))
}

// registryFrom returns the type registry over the store, holding the nesting limit depth names.
func registryFrom(depth int, store content.TypeStore) *content.Registry {
	return content.NewRegistry(store).WithFieldDepth(depth)
}

// loadRunConfig reads the server settings from the environment.
func loadRunConfig(getenv func(string) string) (runConfig, error) {
	env := settingsEnv(getenv)
	databaseURL, err := env.Required("DATABASE_URL")
	if err != nil {
		return runConfig{}, err
	}
	trustedProxies, err := gonsole.Parse(env, "TRUSTED_PROXIES", nil, ratelimit.ParseTrustedProxies)
	if err != nil {
		return runConfig{}, err
	}
	settings, err := timingsFrom(env)
	if err != nil {
		return runConfig{}, err
	}
	if settings.fieldDepth, err = fieldDepthFrom(getenv); err != nil {
		return runConfig{}, err
	}
	if settings.timeouts, err = env.Timeouts(timeoutDefaults); err != nil {
		return runConfig{}, err
	}
	if err := sectionsFrom(env, &settings); err != nil {
		return runConfig{}, err
	}
	settings.databaseURL = databaseURL
	settings.siteTitle = env.Value("SITE_TITLE")
	settings.trustedProxies = trustedProxies
	if err := publicAddressFrom(env, &settings); err != nil {
		return runConfig{}, err
	}
	return settings, nil
}

// publicAddressFrom reads the public address and the invitation settings that hang off it into held.
func publicAddressFrom(env gonsole.Env, held *runConfig) error {
	publicURL, err := gonsole.Parse(env, "PUBLIC_URL", nil, server.ParsePublicURL)
	if err != nil {
		return err
	}
	held.publicURL = publicURL
	return invitationsFrom(env, held)
}

// sectionsFrom reads the list, admin folder, cron, superuser, database wait, update, install and place settings.
func sectionsFrom(env gonsole.Env, held *runConfig) error {
	lists, err := listSettingsFrom(env)
	if err != nil {
		return err
	}
	held.lists = lists
	if held.webDir, err = webDirFrom(env); err != nil {
		return err
	}
	if held.cron, err = cronSettingsFrom(env); err != nil {
		return err
	}
	if held.superuser, err = superuserPolicyFrom(env); err != nil {
		return err
	}
	if held.databaseWait, err = databaseWaitFrom(env); err != nil {
		return err
	}
	if held.updates, err = updateSettingsFrom(env); err != nil {
		return err
	}
	if err = installFrom(env, held); err != nil {
		return err
	}
	return placesFrom(env, held)
}

// installFrom reads the install settings, then the SQLite backup schedule in their folders and margin, into held.
func installFrom(env gonsole.Env, held *runConfig) error {
	install, err := updater.SettingsFrom(env)
	if err != nil {
		return err
	}
	held.install = install
	backups := updater.BackupSettings{Layout: install.Layout(), DiskMargin: install.DiskMargin}
	held.backups, err = backupScheduleFrom(env, backups)
	return err
}

// mediaDirFrom returns the media folder the settings name, else the one inside a data folder they name.
func mediaDirFrom(env gonsole.Env) string {
	named, data := env.Value("MEDIA_DIR"), env.Value("DATA_DIR")
	if named != "" || data == "" {
		return named
	}
	return filepath.Join(data, "data", "media")
}

// placesFrom reads where the site finds its themes and media and where it listens into held.
func placesFrom(env gonsole.Env, held *runConfig) error {
	held.themesDir = env.Value("THEMES_DIR")
	held.theme = env.Value("THEME")
	held.nodeBin = valueOr(env, "NODE_BIN", "node")
	held.mediaDir = mediaDirFrom(env)
	listening, err := listeningFrom(env, *held)
	held.listening = listening
	return err
}

// webDirFrom returns the admin folder the settings name, refusing one whose index.html it cannot read.
func webDirFrom(env gonsole.Env) (string, error) {
	dir := env.Value("WEB_DIR")
	if dir == "" {
		return "", nil
	}
	_, err := fs.ReadFile(os.DirFS(dir), "index.html")
	switch {
	case err == nil:
		return dir, nil
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%s names %q, which holds no index.html, so unset it to serve the admin built into "+
			"this binary", env.Key("WEB_DIR"), dir)
	}
	return "", fmt.Errorf("%s names %q, whose index.html cannot be read, so fix it or unset it to serve the admin "+
		"built into this binary: %w", env.Key("WEB_DIR"), dir, err)
}

// valueOr returns the setting's value, or fallback when it is empty.
func valueOr(env gonsole.Env, name, fallback string) string {
	if value := env.Value(name); value != "" {
		return value
	}
	return fallback
}
