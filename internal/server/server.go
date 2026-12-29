// SPDX-License-Identifier: Apache-2.0

// Package server exposes the CMS core over a JSON HTTP API.
package server

import (
	"cmp"
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/gouncer"
	"github.com/gopherium/gouncer/authkit"
	"github.com/gopherium/gouncer/authkit/ratelimit"
	"github.com/gopherium/gouncer/avatar"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/media"
	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/publicsite"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
	"github.com/gopherium/gophenberg/sdk"
)

// sessionCookieName scopes the login cookie to this product.
const sessionCookieName = "__Host-gophenberg_session"

// UserStore persists the accounts the server signs in, administers and invites.
type UserStore interface {
	authkit.AdminStore
	authkit.InviteStore
	// UsersByIDs returns the accounts holding the ids in one read.
	UsersByIDs(ctx context.Context, ids []uuid.UUID) ([]gouncer.User, error)
}

// Config carries the stores and plugin surfaces the server serves.
type Config struct {
	Users UserStore
	// Content persists the content the CMS serves.
	Content content.Store
	// Types persists the content type registry. Nil leaves the registry routes unhandled.
	Types content.TypeStore
	// Registry is the content registry the server shares with the host, built over Types when nil.
	Registry *content.Registry
	// Plugins maps a plugin id to its HTTP handler.
	Plugins map[string]http.Handler
	// PluginPublicPaths maps a plugin id to its session-exempt paths.
	PluginPublicPaths map[string][]string
	// InstalledPlugins answers the plugins the site holds and the state of each. Nil leaves the plugin list unhandled.
	InstalledPlugins InstalledPlugins
	// PluginSettings describes, checks and saves the settings of each plugin. Nil leaves their routes unhandled.
	PluginSettings PluginSettings
	// PluginSettingsStore keeps the plugin settings an administrator saves. Nil leaves their routes unhandled.
	PluginSettingsStore pluginsettings.Store
	// PluginHead answers the tags plugins add to the head of the built-in site's pages. Nil adds none.
	PluginHead publicsite.HeadSource
	// ContentChanges hears each saved write of an item. Nil tells no one.
	ContentChanges ContentChanges
	// Web serves the single-page app under the admin base path. Nil leaves the admin paths unhandled.
	Web fs.FS
	// SiteTitle names the public site in its chrome.
	SiteTitle string
	// TrustedProxies lists the CIDR ranges trusted to set X-Forwarded-For.
	TrustedProxies []string
	// PublicURL is the address visitors reach the site at. Nil judges each write by the request itself.
	PublicURL *url.URL
	// Logger gets the server's warnings, errors, backup downloads and backup deletes. Nil discards it.
	Logger *slog.Logger
	// Theme serves the public site while it is healthy. Nil leaves the built-in renderer serving.
	Theme Theme
	// Themes is the managed themes directory. Nil leaves the theme routes unhandled.
	Themes Themes
	// Media is the media library uploads land in. Nil leaves the media routes unhandled.
	Media MediaLibrary
	// MediaStore persists the media library. Nil leaves the media routes unhandled.
	MediaStore media.Store
	// MediaFiles serves the stored uploads publicly. Nil leaves the media prefix reserved but empty.
	MediaFiles fs.FS
	// Cache is how long each kind of public answer may be kept. A zero window applies its default.
	Cache CachePolicy
	// ThemeTimeout is how long a theme has to begin answering. Zero applies the default.
	ThemeTimeout time.Duration
	// Version is the application version reported at /api/version.
	Version string
	// Settings persists the values the site chooses for itself. Nil leaves the site default unread.
	Settings SiteSettings
	// Readers persists the values one reader chooses. Nil leaves the locale preference unhandled.
	Readers ReaderSettings
	// DefinitionsImportCap is the largest definitions file an import takes. Zero applies its default.
	DefinitionsImportCap int64
	// UploadTimeout is how long a media or theme upload has to arrive. Zero applies its default.
	UploadTimeout time.Duration
	// Declarations is what every plugin declared at the last boot, by the plugin that declared it.
	Declarations definitions.Walked
	// Lists is what the admin lists read once. A zero value serves its default.
	Lists ListSettings
	// Roles holds the roles accounts take and the capabilities each carries. Nil holds the core's roles alone.
	Roles *goncierge.Registry
	// DefaultRole is the role Add User starts on, served with the settings. Empty serves the member role.
	DefaultRole string
	// Cron owns the cron runs that visits and the cron address start. Nil leaves both off.
	Cron *CronRuns
	// CronSecret is the bearer secret the cron address asks for. Empty leaves the address unserved.
	CronSecret string
	// CronOnVisits lets each answered request start the cron jobs.
	CronOnVisits bool
	// Avatars is how the site draws the author and account avatars the admin shows. A zero value draws initials.
	Avatars avatar.Options
	// Updates answers the update routes. Nil leaves them unhandled.
	Updates UpdateChecks
	// UpdatesCheckAge is how long after one check the update routes refuse to run another.
	UpdatesCheckAge time.Duration
	// UpdatesScreen is how often the Updates screen asks for progress and how long it waits, served with the settings.
	UpdatesScreen UpdatesScreen
	// SQLiteBackupFolder is the folder of the SQLite file's backups. Empty makes the backup routes answer 404.
	SQLiteBackupFolder backupfiles.Folder
	// BackupDownloadWriteTimeout is how long one write of a backup download may wait for the client. Zero means a minute.
	BackupDownloadWriteTimeout time.Duration
	// InviteSender mails each activation link. Nil answers the link to the reader who invited.
	InviteSender authkit.InviteSender
	// InviteTTL is how long an activation link lives. Zero applies authkit's default.
	InviteTTL time.Duration
}

// rolesOf returns the roles the configuration hands over, or the core's alone when it hands none.
func rolesOf(cfg Config) *goncierge.Registry {
	if cfg.Roles != nil {
		return cfg.Roles
	}
	return role.Registry()
}

// defaultRoleOf returns the role the configuration names for Add User, or the member role when it names none.
func defaultRoleOf(cfg Config) string {
	return cmp.Or(cfg.DefaultRole, role.Member)
}

// registryOf returns the registry the configuration hands over, or one built over its type store.
func registryOf(cfg Config) *content.Registry {
	if cfg.Registry != nil {
		return cfg.Registry
	}
	return content.NewRegistry(cfg.Types)
}

// loggerOf returns the logger the configuration names, or one that discards when it names none.
func loggerOf(cfg Config) *slog.Logger {
	if cfg.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return cfg.Logger
}

// NewServer returns the HTTP handler serving the CMS API. Every route
// requires a login session except login, activate, logout, and each
// plugin's declared public paths.
func NewServer(cfg Config) http.Handler {
	roles := rolesOf(cfg)
	privileged := roles.HoldersOf(string(role.ManageUsers))
	auth := authkit.New(authkit.Config{
		Store: cfg.Users, CookieName: sessionCookieName, Privileged: privileged, Capabilities: roles,
	})
	admin := authkit.NewAdmin(authkit.AdminConfig{
		Store: cfg.Users, Privileged: privileged, Roles: roles, Avatars: &cfg.Avatars, AvatarSize: usersListAvatar,
	})
	invitations := invitationsOf(cfg, roles, auth, admin)
	s := &server{
		auth: auth, users: cfg.Users, content: cfg.Content, themes: cfg.Themes,
		media: cfg.Media, mediaStore: cfg.MediaStore, version: cfg.Version,
		settings: cfg.Settings, readers: cfg.Readers, staff: roles.HoldersOf(string(role.AccessAdmin)),
		types:          registryOf(cfg),
		definitionsCap: definitionsCapOf(cfg),
		uploadTimeout:  uploadTimeoutOf(cfg),
		declarations:   cfg.Declarations,
		logger:         loggerOf(cfg),
		lists:          listsOf(cfg),
		avatars:        cfg.Avatars,
		defaultRole:    defaultRoleOf(cfg),
		updatesScreen:  cfg.UpdatesScreen,
		changes:        cfg.ContentChanges,
	}
	s.addresses = content.NewResolver(cfg.Content, s.types)
	headers := headersFor(cfg.Cache)
	router := chi.NewRouter()
	router.Use(trustForwarded(cfg.TrustedProxies))
	router.Use(crossOriginProtection(cfg.TrustedProxies, cfg.PublicURL, cfg.Logger))
	router.Use(afterVisits(cfg.Cron, cfg.CronOnVisits))
	router.With(ratelimit.Middleware(ratelimit.Config{TrustedProxies: cfg.TrustedProxies})).
		Post("/api/auth/login", auth.Login)
	router.With(ratelimit.ResolveClientIP(cfg.TrustedProxies)).Post("/api/auth/activate", invitations.Activate)
	mountCron(router, cfg, s.logger)
	router.Post("/api/auth/logout", auth.Logout)
	router.Route("/api/locale", func(locale chi.Router) {
		locale.Use(contentHeaders(readerCacheControl))
		locale.Get("/", s.handleLocaleGet())
	})
	router.Route("/api/content/v1", func(public chi.Router) {
		public.Use(contentHeaders(headers.content))
		public.Get("/", s.handleContentHandshake())
		public.Get("/items", s.handlePublishedList())
		public.Get("/resolve", s.handleContentResolve())
	})
	router.Group(func(signedIn chi.Router) {
		signedIn.Use(readerOnly, auth.RequireSession)
		s.mountSignedIn(signedIn, auth, cfg)
	})
	router.Group(func(staff chi.Router) {
		staff.Use(readerOnly, auth.RequireSession, auth.RequireCapability(string(role.AccessAdmin)))
		s.mountStaff(staff, cfg)
	})
	router.Group(func(privileged chi.Router) {
		privileged.Use(readerOnly, auth.RequireSession, auth.RequirePrivilege)
		s.mountAccounts(privileged, admin, invitations)
	})
	router.Group(func(gated chi.Router) {
		gated.Use(readerOnly, auth.RequireSession)
		s.mountAdmin(gated, auth, cfg)
	})
	pluginRoutes := pluginRouteSettings(auth, s.logger)
	for id, handler := range cfg.Plugins {
		prefix := sdk.PluginRoutesPrefix + id
		guarded := pluginkit.Protect(id, handler, cfg.PluginPublicPaths[id], pluginRoutes)
		router.Mount(prefix, http.StripPrefix(prefix, guarded))
	}
	router.With(identify(cfg.Version)).Handle(assetPrefix+"/*", siteAssets(cfg.Web, headers.asset))
	if cfg.MediaFiles != nil {
		router.With(identify(cfg.Version)).Handle(mediaPrefix+"/*", cacheStamped(mediaAssets(cfg.MediaFiles), headers.media))
	}
	site := builtInSite(cfg, s.types)
	renderer := identify(cfg.Version)(site)
	themed := s.themedWithCanonical(cfg, themedSite(cfg.Theme, site, cfg.ThemeTimeout))
	public := identify(cfg.Version)(themed)
	router.NotFound(fallbackHandler(adminApp(cfg, headers.adminAsset, s.lists.DialogWriteTimeout), renderer, public))
	return router
}

// themedWithCanonical puts the built-in site's canonical listing
// redirect ahead of a healthy theme when the content wiring allows it.
func (s *server) themedWithCanonical(cfg Config, themed http.Handler) http.Handler {
	if cfg.Content == nil || cfg.Types == nil {
		return themed
	}
	return publicsite.CanonicalRedirect(publicsite.Config{
		Content: cfg.Content, Types: s.types,
		BeforeRedirect: func(w http.ResponseWriter, r *http.Request) {
			if cfg.Theme != nil && cfg.Theme.Held() && !cfg.Theme.Healthy() {
				w.Header().Set("Cache-Control", uncachedControl)
			}
		},
	}, themed)
}

// mountSignedIn registers the routes every signed in role reaches, a member included.
func (s *server) mountSignedIn(r chi.Router, auth *authkit.Handlers, cfg Config) {
	r.Get("/api/auth/session", auth.Session)
	if cfg.Readers != nil {
		r.Patch("/api/locale", s.handleLocalePatch())
	}
}

// mountStaff registers the routes every role carrying access_admin reaches.
func (s *server) mountStaff(r chi.Router, cfg Config) {
	if cfg.Types != nil {
		r.Get("/api/types", s.handleTypeList())
		r.Get("/api/groups", s.handleGroupList())
		r.Get("/api/groups/params", s.handleGroupParams())
	}
	r.Get("/api/content", s.handleContentList())
	r.Post("/api/content", s.handleContentCreate())
	r.Delete("/api/content/trash", s.handleTrashEmpty())
	r.Get("/api/content/{id}", s.handleContentGet())
	r.Patch("/api/content/{id}", s.handleContentPatch())
	r.Delete("/api/content/{id}", s.handleContentDelete())
	r.Post("/api/content/{id}/restore", s.handleContentRestore())
	r.Post("/api/content/{id}/autosave", s.handleAutosaveSave())
	r.Get("/api/content/{id}/autosave", s.handleAutosaveGet())
	r.Get("/api/content/{id}/revisions", s.handleRevisionList())
	r.Get("/api/content/{id}/revisions/{revisionID}", s.handleRevisionGet())
	r.Delete("/api/content/{id}/revisions/{revisionID}", s.handleRevisionDelete())
	r.Get("/api/version", s.handleVersion())
	r.Get("/api/authors", s.handleAuthorList())
	if cfg.Settings != nil {
		r.Get("/api/settings", s.handleSettingsGet())
	}
	if cfg.Media != nil && cfg.MediaStore != nil {
		r.Get("/api/media", s.handleMediaList())
		r.Post("/api/media", s.handleMediaUpload())
		r.Get("/api/media/{id}", s.handleMediaGet())
		r.Patch("/api/media/{id}", s.handleMediaPatch())
		r.Delete("/api/media/{id}", s.handleMediaDelete())
	}
}

// mountAdmin registers the administration routes, each area behind the capability it asks for.
func (s *server) mountAdmin(r chi.Router, auth *authkit.Handlers, cfg Config) {
	if cfg.Types != nil {
		r.With(auth.RequireCapability(string(role.ManageTypes))).Group(s.mountModel)
	}
	if cfg.Settings != nil {
		r.With(auth.RequireCapability(string(role.ManageSettings))).Patch("/api/settings", s.handleSettingsPatch())
	}
	if cfg.Themes != nil {
		r.With(auth.RequireCapability(string(role.ManageThemes))).Group(s.mountThemes)
	}
	if cfg.Updates != nil {
		r.With(auth.RequireCapability(string(role.UpdateCore))).Group(func(r chi.Router) {
			r.Get("/api/updates", s.handleUpdatesGet(cfg.Updates))
			r.Post("/api/updates/check", s.handleUpdatesCheck(cfg.Updates, cfg.UpdatesCheckAge))
			r.Post("/api/updates/apply", s.handleUpdatesApply(cfg.Updates))
		})
	}
	if cfg.InstalledPlugins != nil {
		requireActivatePlugins := auth.RequireCapability(string(role.ActivatePlugins))
		r.With(requireActivatePlugins).Get("/api/plugin-admin", s.handlePluginList(cfg.InstalledPlugins))
	}
	if servesPluginSettings(cfg) {
		settingsHandlers := pluginSettingsHandlersOf(cfg)
		r.With(auth.RequireCapability(string(role.ManageSettings))).Group(func(r chi.Router) {
			r.Get("/api/plugin-admin/{id}/settings", settingsHandlers.handleGet)
			r.Patch("/api/plugin-admin/{id}/settings", settingsHandlers.handlePatch)
		})
	}
	backupRoutes := r.With(
		auth.RequireCapability(string(role.DownloadBackups)), ratelimit.ResolveClientIP(cfg.TrustedProxies),
	)
	backupRoutes.Get("/api/sqlite-backups", s.handleSQLiteBackupList(cfg.SQLiteBackupFolder))
	backupRoutes.Get("/api/sqlite-backups/{name}",
		s.handleSQLiteBackupDownload(cfg.SQLiteBackupFolder, backupDownloadWriteTimeoutOf(cfg)))
	r.With(auth.RequireCapability(string(role.DeleteBackups)), ratelimit.ResolveClientIP(cfg.TrustedProxies)).
		Delete("/api/sqlite-backups/{name}", s.handleSQLiteBackupDelete(cfg.SQLiteBackupFolder))
}

// mountAccounts registers the account routes only a privileged role reaches.
func (s *server) mountAccounts(r chi.Router, admin *authkit.AdminHandlers, invitations *authkit.Invitations) {
	r.Get("/api/users", admin.List)
	r.Post("/api/users", admin.Create)
	r.Post("/api/users/invite", invitations.Invite)
	r.Post("/api/users/invite/resend", invitations.Resend)
	r.Get("/api/users/post-counts", s.handleUserPostCounts())
	r.Patch("/api/users/{id}", admin.SetDisabled)
	r.Put("/api/users/{id}/role", admin.SetRole)
}

// mountModel registers the routes that reshape the content model.
func (s *server) mountModel(r chi.Router) {
	r.Post("/api/types", s.handleTypeCreate())
	r.Patch("/api/types/{key}", s.handleTypePatch())
	r.Delete("/api/types/{key}", s.handleTypeDelete())
	r.Post("/api/groups", s.handleGroupCreate())
	r.Put("/api/groups/order", s.handleGroupOrder())
	r.Patch("/api/groups/{id}", s.handleGroupPatch())
	r.Delete("/api/groups/{id}", s.handleGroupDelete())
	r.Post("/api/groups/{id}/fields", s.handleGroupFieldCreate())
	r.Put("/api/groups/{id}/fields/order", s.handleGroupFieldOrder())
	r.Patch("/api/groups/{id}/fields/{fieldKey}", s.handleGroupFieldPatch())
	r.Delete("/api/groups/{id}/fields/{fieldKey}", s.handleGroupFieldDelete())
	r.Post("/api/groups/{id}/fields/{fieldPath}/move", s.handleGroupFieldMove())
	r.Post("/api/groups/{id}/fields/{fieldPath}", s.handleSubFieldCreate())
	r.Delete("/api/groups/{id}/inside/{fieldPath}", s.handleSubFieldDelete())
	r.Put("/api/groups/{id}/inside/{fieldPath}/order", s.handleSubFieldOrder())
	r.Get("/api/definitions", s.handleDefinitionsExport())
	r.Post("/api/definitions/plan", s.handleDefinitionsPlan())
	r.Post("/api/definitions/apply", s.handleDefinitionsApply())
	r.Get("/api/definitions/mismatches", s.handleDefinitionsMismatches())
	r.Post("/api/definitions/adopt", s.handleDefinitionsAdopt())
}

// mountThemes registers the routes that install and switch themes.
func (s *server) mountThemes(r chi.Router) {
	r.Get("/api/themes", s.handleThemeList())
	r.Post("/api/themes", s.handleThemeUpload())
	r.Post("/api/themes/active", s.handleThemeActivate())
	r.Delete("/api/themes/active", s.handleThemeDeactivate())
	r.Post("/api/themes/rollback", s.handleThemeRollback())
}

type server struct {
	auth       *authkit.Handlers
	users      UserStore
	content    content.Store
	types      *content.Registry
	addresses  *content.Resolver
	themes     Themes
	media      MediaLibrary
	mediaStore media.Store
	settings   SiteSettings
	readers    ReaderSettings
	version    string
	staff      []string

	definitionsCap int64
	uploadTimeout  time.Duration
	declarations   definitions.Walked
	logger         *slog.Logger
	lists          ListSettings
	avatars        avatar.Options
	defaultRole    string
	updatesScreen  UpdatesScreen
	changes        ContentChanges
}
