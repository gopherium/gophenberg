// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/server"
)

// mismatchesPath is where the definitions that do not match the plugins are listed.
const mismatchesPath = "/api/definitions/mismatches"

// adoptPath is where the site takes a plugin's definition over.
const adoptPath = "/api/definitions/adopt"

// walkedServer returns a signed in admin handler whose boot walk is the given one, and the store beneath it.
func walkedServer(t *testing.T, walked definitions.Walked) (http.Handler, *fakeTypeStore) {
	t.Helper()
	users := newFakeUserStore()
	addAda(t, users)
	types := newFakeTypeStore()
	handler := server.NewServer(server.Config{
		Users: users, Content: newFakePostStore(), Types: types, Declarations: walked,
	})
	cookie := loginCookie(t, handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(cookie)
		handler.ServeHTTP(w, r)
	}), types
}

// mismatchesResponse is the mismatch listing as the admin API answers it.
type mismatchesResponse struct {
	Orphans []struct {
		Subject string `json:"subject"`
		Key     string `json:"key"`
		Origin  string `json:"origin"`
	} `json:"orphans"`
	Collisions []struct {
		Subject string `json:"subject"`
		Key     string `json:"key"`
		Origin  string `json:"origin"`
	} `json:"collisions"`
}

func TestMismatchesNameTheGroupNoPluginDeclaresAnyMore(t *testing.T) {
	t.Parallel()

	handler, typeStore := walkedServer(t, definitions.Walked{})
	if _, err := typeStore.CreateGroup(t.Context(), content.Group{
		Key: "event-details", Title: "Event details", Origin: "events",
	}); err != nil {
		t.Fatalf("CreateGroup() error = %v, want nil", err)
	}

	recorder := doRequest(t, handler, http.MethodGet, mismatchesPath, "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", recorder.Code, http.StatusOK, recorder.Body)
	}
	var mismatches mismatchesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &mismatches); err != nil {
		t.Fatalf("decoding the mismatches: %v", err)
	}
	if len(mismatches.Orphans) != 1 || mismatches.Orphans[0].Key != "event-details" ||
		mismatches.Orphans[0].Origin != "events" {
		t.Errorf("orphans = %+v, want the group the events plugin left behind", mismatches.Orphans)
	}
}

func TestMismatchesNameTheKeyAPluginCouldNotClaim(t *testing.T) {
	t.Parallel()

	handler, typeStore := walkedServer(t, definitions.Walked{
		"events": {Skipped: []definitions.Held{{Subject: "group", Key: "extras"}}},
	})
	if _, err := typeStore.CreateGroup(t.Context(), content.Group{Key: "extras", Title: "Extras"}); err != nil {
		t.Fatalf("CreateGroup() error = %v, want nil", err)
	}

	recorder := doRequest(t, handler, http.MethodGet, mismatchesPath, "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", recorder.Code, http.StatusOK, recorder.Body)
	}
	var mismatches mismatchesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &mismatches); err != nil {
		t.Fatalf("decoding the mismatches: %v", err)
	}
	if len(mismatches.Collisions) != 1 || mismatches.Collisions[0].Key != "extras" {
		t.Errorf("collisions = %+v, want the key the events plugin could not claim", mismatches.Collisions)
	}
}

func TestMismatchesListEachKindAsAnArrayOnASiteWithNone(t *testing.T) {
	t.Parallel()

	handler, _ := walkedServer(t, definitions.Walked{})

	recorder := doRequest(t, handler, http.MethodGet, mismatchesPath, "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", recorder.Code, http.StatusOK, recorder.Body)
	}
	for _, emptyList := range []string{`"orphans":[]`, `"collisions":[]`, `"nesting_kept":[]`} {
		if !strings.Contains(recorder.Body.String(), emptyList) {
			t.Errorf("body = %s, want %s", recorder.Body, emptyList)
		}
	}
}

func TestMismatchesReportARegistryItCannotRead(t *testing.T) {
	t.Parallel()

	handler, typeStore := walkedServer(t, definitions.Walked{})
	typeStore.listErr = errRegistryDown

	recorder := doRequest(t, handler, http.MethodGet, mismatchesPath, "")

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
}

func TestAdoptTakesTheGroupOverAsTheSites(t *testing.T) {
	t.Parallel()

	handler, types := walkedServer(t, definitions.Walked{})
	if _, err := types.CreateGroup(t.Context(), content.Group{
		Key: "event-details", Title: "Event details", Origin: "events",
	}); err != nil {
		t.Fatalf("CreateGroup() error = %v, want nil", err)
	}

	recorder := doRequest(t, handler, http.MethodPost, adoptPath, `{"subject":"group","key":"event-details"}`)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d, body %s", recorder.Code, http.StatusNoContent, recorder.Body)
	}
	groups, err := types.ListGroups(t.Context())
	if err != nil {
		t.Fatalf("ListGroups() error = %v, want nil", err)
	}
	for _, held := range groups {
		if held.Key == "event-details" && held.Origin != "" {
			t.Errorf("the group names %q as its origin, want the site owning it", held.Origin)
		}
	}
}

func TestAdoptTakesTheFieldsInsideAContainerOverToo(t *testing.T) {
	t.Parallel()

	handler, types := walkedServer(t, definitions.Walked{})
	group, err := types.CreateGroup(t.Context(), content.Group{
		Key: "event-details", Title: "Event details", Origin: "events",
	})
	if err != nil {
		t.Fatalf("CreateGroup() error = %v, want nil", err)
	}
	section, err := types.CreateFieldInGroup(t.Context(), group.ID, content.Field{
		Key: "schedule", Label: "Schedule", Kind: content.FieldKindSection, Origin: "events",
	}, nil)
	if err != nil {
		t.Fatalf("CreateFieldInGroup() error = %v, want nil", err)
	}
	if _, err := types.CreateSubField(t.Context(), section.ID, content.Field{
		Key: "doors", Label: "Doors", Kind: content.FieldKindDate, Origin: "events",
	}, content.DefaultFieldDepth); err != nil {
		t.Fatalf("CreateSubField() error = %v, want nil", err)
	}

	recorder := doRequest(t, handler, http.MethodPost, adoptPath, `{"subject":"group","key":"event-details"}`)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d, body %s", recorder.Code, http.StatusNoContent, recorder.Body)
	}
	groups, err := types.ListGroups(t.Context())
	if err != nil {
		t.Fatalf("ListGroups() error = %v, want nil", err)
	}
	for _, held := range groups {
		if held.Key != "event-details" {
			continue
		}
		if len(held.Fields) != 1 || len(held.Fields[0].Fields) != 1 {
			t.Fatalf("the group holds %+v, want the section with its field inside", held.Fields)
		}
		if held.Fields[0].Fields[0].Origin != "" {
			t.Errorf("the field inside names %q as its origin, want the site owning it too",
				held.Fields[0].Fields[0].Origin)
		}
	}
}

func TestAdoptRefusesABodyItCannotRead(t *testing.T) {
	t.Parallel()

	handler, _ := walkedServer(t, definitions.Walked{})

	recorder := doRequest(t, handler, http.MethodPost, adoptPath, `{"surprise":true}`)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d, body %s", recorder.Code, http.StatusBadRequest, recorder.Body)
	}
}

func TestAdoptReportsADefinitionTheSiteDoesNotHold(t *testing.T) {
	t.Parallel()

	handler, _ := walkedServer(t, definitions.Walked{})

	recorder := doRequest(t, handler, http.MethodPost, adoptPath, `{"subject":"type","key":"nowhere"}`)

	if recorder.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d, body %s", recorder.Code, http.StatusNotFound, recorder.Body)
	}
}
