// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/gopherium/gophenberg/internal/mediahost"
	"github.com/gopherium/gophenberg/internal/pluginsettings/pluginsettingstest"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/server"
)

// route names one method and pattern the router serves.
type route struct {
	method  string
	pattern string
}

// publicRoutes names the API routes served without a session.
var publicRoutes = []route{
	{http.MethodPost, "/api/auth/login"},
	{http.MethodPost, "/api/auth/activate"},
	{http.MethodPost, "/api/auth/logout"},
	{http.MethodGet, "/api/locale"},
	{http.MethodGet, "/api/content/v1"},
	{http.MethodGet, "/api/content/v1/items"},
	{http.MethodGet, "/api/content/v1/resolve"},
	{http.MethodPost, "/api/cron"},
}

// everyoneRoutes names the API routes every signed in role reaches, a member included.
var everyoneRoutes = []route{
	{http.MethodGet, "/api/auth/session"},
	{http.MethodPatch, "/api/locale"},
}

// staffRoutes names the API routes every role carrying access_admin reaches.
var staffRoutes = []route{
	{http.MethodGet, "/api/types"},
	{http.MethodGet, "/api/groups"},
	{http.MethodGet, "/api/groups/params"},
	{http.MethodGet, "/api/content"},
	{http.MethodPost, "/api/content"},
	{http.MethodDelete, "/api/content/trash"},
	{http.MethodGet, "/api/content/{id}"},
	{http.MethodPatch, "/api/content/{id}"},
	{http.MethodDelete, "/api/content/{id}"},
	{http.MethodPost, "/api/content/{id}/restore"},
	{http.MethodPost, "/api/content/{id}/autosave"},
	{http.MethodGet, "/api/content/{id}/autosave"},
	{http.MethodGet, "/api/content/{id}/revisions"},
	{http.MethodGet, "/api/content/{id}/revisions/{revisionID}"},
	{http.MethodDelete, "/api/content/{id}/revisions/{revisionID}"},
	{http.MethodGet, "/api/version"},
	{http.MethodGet, "/api/authors"},
	{http.MethodGet, "/api/settings"},
	{http.MethodGet, "/api/media"},
	{http.MethodPost, "/api/media"},
	{http.MethodGet, "/api/media/{id}"},
	{http.MethodPatch, "/api/media/{id}"},
	{http.MethodDelete, "/api/media/{id}"},
}

// adminRoutes names the API routes only a privileged role reaches.
var adminRoutes = []route{
	{http.MethodGet, "/api/users"},
	{http.MethodPost, "/api/users"},
	{http.MethodPost, "/api/users/invite"},
	{http.MethodPost, "/api/users/invite/resend"},
	{http.MethodGet, "/api/users/post-counts"},
	{http.MethodPatch, "/api/users/{id}"},
	{http.MethodPut, "/api/users/{id}/role"},
	{http.MethodPost, "/api/types"},
	{http.MethodPatch, "/api/types/{key}"},
	{http.MethodDelete, "/api/types/{key}"},
	{http.MethodGet, "/api/definitions"},
	{http.MethodPost, "/api/definitions/plan"},
	{http.MethodPost, "/api/definitions/apply"},
	{http.MethodGet, "/api/definitions/mismatches"},
	{http.MethodPost, "/api/definitions/adopt"},
	{http.MethodPost, "/api/groups"},
	{http.MethodPut, "/api/groups/order"},
	{http.MethodPatch, "/api/groups/{id}"},
	{http.MethodDelete, "/api/groups/{id}"},
	{http.MethodPost, "/api/groups/{id}/fields"},
	{http.MethodPut, "/api/groups/{id}/fields/order"},
	{http.MethodPatch, "/api/groups/{id}/fields/{fieldKey}"},
	{http.MethodDelete, "/api/groups/{id}/fields/{fieldKey}"},
	{http.MethodPost, "/api/groups/{id}/fields/{fieldPath}/move"},
	{http.MethodPost, "/api/groups/{id}/fields/{fieldPath}"},
	{http.MethodDelete, "/api/groups/{id}/inside/{fieldPath}"},
	{http.MethodPut, "/api/groups/{id}/inside/{fieldPath}/order"},
	{http.MethodPatch, "/api/settings"},
	{http.MethodGet, "/api/themes"},
	{http.MethodPost, "/api/themes"},
	{http.MethodPost, "/api/themes/active"},
	{http.MethodDelete, "/api/themes/active"},
	{http.MethodPost, "/api/themes/rollback"},
	{http.MethodGet, "/api/updates"},
	{http.MethodPost, "/api/updates/check"},
	{http.MethodPost, "/api/updates/apply"},
	{http.MethodGet, "/api/plugin-admin"},
	{http.MethodGet, "/api/plugin-admin/{id}/settings"},
	{http.MethodPatch, "/api/plugin-admin/{id}/settings"},
	{http.MethodGet, "/api/sqlite-backups"},
	{http.MethodGet, "/api/sqlite-backups/{name}"},
	{http.MethodDelete, "/api/sqlite-backups/{name}"},
}

// memorySiteSettings answers the site wide settings from memory.
type memorySiteSettings struct{}

// Lookup answers no stored value.
func (memorySiteSettings) Lookup(context.Context, string) (string, bool, error) {
	return "", false, nil
}

// Save accepts the values without storing them.
func (memorySiteSettings) Save(context.Context, map[string]string) error { return nil }

// memoryReaderSettings answers one reader's settings from memory.
type memoryReaderSettings struct{}

// Lookup answers no stored value.
func (memoryReaderSettings) Lookup(context.Context, uuid.UUID, string) (string, bool, error) {
	return "", false, nil
}

// Save accepts the value without storing it.
func (memoryReaderSettings) Save(context.Context, uuid.UUID, string, string) error { return nil }

// newGateServer returns a router carrying every optional surface, and an author's cookie.
func newGateServer(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	return gateServerAs(t, role.Author)
}

// gateServerAs returns a router carrying every optional surface, and the cookie of an account holding accountRole.
func gateServerAs(t *testing.T, accountRole string) (http.Handler, *http.Cookie) {
	t.Helper()
	users := newFakeUserStore()
	addAda(t, users)
	addWithRole(t, users, "author@example.com", "Maria Perez", accountRole)
	handler := server.NewServer(server.Config{
		Users:      users,
		Content:    newFakePostStore(),
		Types:      newFakeTypeStore(),
		Themes:     listOnlyFailsThemes{},
		Settings:   memorySiteSettings{},
		Readers:    memoryReaderSettings{},
		Media:      mediahost.New(mediahost.Config{Dir: t.TempDir()}),
		MediaStore: newFakeMediaStore(),
		Cron:       server.NewCronRuns(&recordedJobs{}, time.Minute, time.Now),
		CronSecret: cronSecret,
		Updates:    &storedUpdates{},

		InstalledPlugins:    heldPlugins{},
		PluginSettings:      notesSet(nil),
		PluginSettingsStore: pluginsettingstest.NewMemoryStore(),
	})
	recorder := doLogin(t, handler, `{"email":"author@example.com","password":"correct horse battery"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s login status = %d, want %d", accountRole, recorder.Code, http.StatusOK)
	}
	return handler, sessionCookie(t, recorder)
}

// walkAPIRoutes returns every API route the router serves.
func walkAPIRoutes(t *testing.T, handler http.Handler) map[route]bool {
	t.Helper()
	router, isRouter := handler.(chi.Routes)
	if !isRouter {
		t.Fatal("the server handler is not a chi router, want one the walk can read")
	}
	walked := map[route]bool{}
	err := chi.Walk(router, func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(pattern, "/api/") && !strings.HasPrefix(pattern, "/api/plugins/") {
			walked[route{method, strings.TrimSuffix(pattern, "/")}] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the router: %v", err)
	}
	return walked
}

func TestEveryAPIRouteIsClaimedByExactlyOneGroup(t *testing.T) {
	t.Parallel()

	handler, _ := newGateServer(t)
	claimed := map[route]int{}
	for _, group := range [][]route{publicRoutes, everyoneRoutes, staffRoutes, adminRoutes} {
		for _, claim := range group {
			claimed[claim]++
		}
	}

	walked := walkAPIRoutes(t, handler)

	for served := range walked {
		if claimed[served] == 0 {
			t.Errorf("%s %s is served but claimed by no group", served.method, served.pattern)
		}
		if claimed[served] > 1 {
			t.Errorf("%s %s is claimed by %d groups, want exactly one", served.method, served.pattern, claimed[served])
		}
	}
	for claim := range claimed {
		if !walked[claim] {
			t.Errorf("%s %s is claimed but no longer served", claim.method, claim.pattern)
		}
	}
}

// concrete returns the pattern with every parameter replaced by a usable value.
func concrete(pattern string) string {
	parameterReplacer := strings.NewReplacer(
		"{id}", uuid.Nil.String(),
		"{revisionID}", uuid.Nil.String(),
		"{key}", "post",
		"{fieldKey}", "color",
		"{name}", "0.21.0-20261207T101500Z-manual.sqlite",
	)
	return parameterReplacer.Replace(pattern)
}

func TestARoleTheRegistryGivesTheAccountCapabilityReachesTheUsers(t *testing.T) {
	t.Parallel()

	roles := role.Registry()
	if err := roles.Grant("teams", "team_lead", string(role.ManageUsers)); err != nil {
		t.Fatalf("Grant() = %v, want the plugin role granted", err)
	}
	users := newFakeUserStore()
	addWithRole(t, users, "lead@example.com", "Maria Perez", "team_lead")
	handler := server.NewServer(server.Config{Users: users, Roles: roles})
	signedIn := doLogin(t, handler, `{"email":"lead@example.com","password":"correct horse battery"}`)
	if signedIn.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", signedIn.Code, http.StatusOK)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	request.AddCookie(sessionCookie(t, signedIn))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Errorf("GET /api/users status = %d for a role carrying manage_users, want %d", recorder.Code, http.StatusOK)
	}
}

func TestAnUnprivilegedRoleIsRefusedEveryAdminRoute(t *testing.T) {
	t.Parallel()

	for _, held := range []string{role.Author, role.Member} {
		handler, cookie := gateServerAs(t, held)

		for _, gated := range adminRoutes {
			recorder := ask(handler, cookie, call{gated.method, concrete(gated.pattern), "{}"})

			if recorder.Code != http.StatusForbidden {
				t.Errorf("%s %s status = %d, want %d for the %s role",
					gated.method, gated.pattern, recorder.Code, http.StatusForbidden, held)
			}
		}
	}
}

func TestAnAuthorReachesEverySignedInAndStaffRoute(t *testing.T) {
	t.Parallel()

	handler, cookie := newGateServer(t)

	for _, open := range slices.Concat(everyoneRoutes, staffRoutes) {
		recorder := ask(handler, cookie, call{open.method, concrete(open.pattern), "{}"})

		if recorder.Code == http.StatusForbidden {
			t.Errorf("%s %s refused an author with %d, want the role gate to admit it",
				open.method, open.pattern, recorder.Code)
		}
	}
}

func TestAMemberReachesEveryRouteAnySessionReaches(t *testing.T) {
	t.Parallel()

	handler, cookie := gateServerAs(t, role.Member)

	for _, open := range everyoneRoutes {
		recorder := ask(handler, cookie, call{open.method, concrete(open.pattern), `{"locale":"es-ES"}`})

		if recorder.Code == http.StatusForbidden {
			t.Errorf("%s %s refused a member with %d, want it admitted", open.method, open.pattern, recorder.Code)
		}
	}
}

func TestAMemberIsRefusedEveryStaffRouteForTheAdminCapability(t *testing.T) {
	t.Parallel()

	handler, cookie := gateServerAs(t, role.Member)
	asked := string(role.AccessAdmin)

	for _, gated := range staffRoutes {
		recorder := ask(handler, cookie, call{gated.method, concrete(gated.pattern), "{}"})

		if recorder.Code != http.StatusForbidden {
			t.Errorf("%s %s answered %d for a member, want 403", gated.method, gated.pattern, recorder.Code)
		}
		got := refusalOf(t, recorder)
		if named, _ := got.Meta["capability"].(string); got.Code != "capability_missing" || named != asked {
			t.Errorf("%s %s refused a member with %+v, want capability_missing naming access_admin",
				gated.method, gated.pattern, got)
		}
	}
}
