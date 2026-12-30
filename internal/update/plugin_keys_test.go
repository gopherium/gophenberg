// SPDX-License-Identifier: Apache-2.0

package update_test

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/update"
)

// pluginKeys returns the keys of a key list that names a list key and a timestamp key of a plugin repository.
func pluginKeys(t *testing.T, k keys, listKey, timestampKey any) []update.ListedKey {
	t.Helper()
	return append(k.keyList(t).Keys,
		update.ListedKey{Role: update.RolePluginList, Multikey: multikey(t, listKey)},
		update.ListedKey{Role: update.RolePluginTimestamp, Multikey: multikey(t, timestampKey)},
	)
}

// putKeyList serves list signed by the first root.
func (s *updateServer) putKeyList(k keys, list update.KeyList) {
	body := marshal(s.t, list)
	s.put(update.KeyListPath, body)
	s.put(update.KeyListPath+update.SignatureSuffix, signLines(s.t, body, k.root1))
}

func TestPluginKeysAreTheKeysNamedForPlugins(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	listKey, timestampKey := newSigner(t), newSigner(t)
	list := k.keyList(t)
	list.Keys = pluginKeys(t, k, listKey.Public(), timestampKey.Public())
	body := marshal(t, list)
	readList, err := update.ReadKeyList(body, signLines(t, body, k.root1), k.trusted(), now)
	if err != nil {
		t.Fatalf("ReadKeyList() error = %v, want a list with plugin keys taken", err)
	}

	got, err := readList.PluginKeys()

	isKey := func(a, b ed25519.PublicKey) bool { return a.Equal(b) }
	if err != nil || !slices.EqualFunc(got.List, []ed25519.PublicKey{listKey.Public().(ed25519.PublicKey)}, isKey) ||
		!slices.EqualFunc(got.Timestamp, []ed25519.PublicKey{timestampKey.Public().(ed25519.PublicKey)}, isKey) {
		t.Errorf("PluginKeys() = %x, %v, want the list key and the timestamp key apart", got, err)
	}
	if len(readList.Signers()) != 2 || len(readList.TimestampKeys()) != 1 {
		t.Error("a plugin key signs for the core, want it kept apart")
	}
}

func TestPluginKeysRejectsAKeyListWithoutUsablePluginKeys(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	listKey, timestampKey := newSigner(t).Public(), newSigner(t).Public()
	for name, tc := range map[string]struct {
		keys []update.ListedKey
		text string
	}{
		"no key for plugins": {keys: k.keyList(t).Keys, text: "names no keys for plugins yet"},
		"no timestamp key for plugins": {
			keys: pluginKeys(t, k, listKey, timestampKey)[:4], text: "names no keys for plugins yet",
		},
		"no list key for plugins": {
			keys: slices.Delete(pluginKeys(t, k, listKey, timestampKey), 3, 4), text: "names no keys for plugins yet",
		},
		"a list key that is not Ed25519": {
			keys: pluginKeys(t, k, &k.root1.PublicKey, timestampKey), text: "its plugin-list key",
		},
		"one key for both": {
			keys: pluginKeys(t, k, listKey, listKey), text: "one key as its plugin-list key and its plugin-timestamp key",
		},
		"the release key as the list key": {
			keys: pluginKeys(t, k, k.release.Public(), timestampKey), text: "one key as its release key and its plugin-list key",
		},
	} {
		list := k.keyList(t)
		list.Keys = tc.keys
		body := marshal(t, list)
		readList, err := update.ReadKeyList(body, signLines(t, body, k.root1), k.trusted(), now)
		if err != nil {
			t.Errorf("ReadKeyList() of a list with %s = %v, want it taken for the core", name, err)
		}

		_, err = readList.PluginKeys()

		if err == nil || !strings.Contains(err.Error(), tc.text) {
			t.Errorf("PluginKeys() of a list with %s = %v, want it rejected saying %q", name, err, tc.text)
		}
	}
}

func TestFetchKeyListReturnsTheListAndKeepsItsSerial(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	server, store := newUpdateServer(t, k, "/mirror", offer("0.21.0", "0.21.0")), newStore()
	if _, err := update.Run(t.Context(), server.config(k), store); err != nil {
		t.Fatal(err)
	}
	newerList := k.keyList(t)
	newerList.Serial = 6
	server.putKeyList(k, newerList)

	list, err := update.FetchKeyList(t.Context(), server.config(k), store)

	if err != nil || list.Serial != 6 {
		t.Fatalf("FetchKeyList() = the list %d, %v, want the list 6", list.Serial, err)
	}
	if got, want := storedSerials(t, store, server, "stable"), (update.Serials{Keys: 6, Index: 9}); got != want {
		t.Errorf("the store holds the serials %+v, want %+v", got, want)
	}
}

func TestFetchKeyListRejectsAnOlderList(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	server, store := newUpdateServer(t, k, ""), newStore()
	if _, err := update.FetchKeyList(t.Context(), server.config(k), store); err != nil {
		t.Fatal(err)
	}
	olderList := k.keyList(t)
	olderList.Serial = 4
	server.putKeyList(k, olderList)

	_, err := update.FetchKeyList(t.Context(), server.config(k), store)

	wantRefused(t, err, "key list of serial 4, older than serial 5 taken before")
	_, err = update.FetchKeyList(t.Context(), server.config(k), newStore())
	wantRefused(t, err, "key list of serial 4, older than serial 5 the timestamp file names")
}

func TestFetchKeyListRejectsAListOlderThanTheOneAnotherCommandTookMeanwhile(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	server, store := newUpdateServer(t, k, ""), newStore()
	store.meanwhile = func(m *memoryStore) {
		m.values["update_serials"] = string(marshal(t, takenSerials{Keys: map[string]int64{server.site(): 6}}))
	}

	_, err := update.FetchKeyList(t.Context(), server.config(k), store)

	wantRefused(t, err, "key list of serial 5, older than serial 6 taken before")
	if got := storedSerials(t, store, server, "stable"); got.Keys != 6 {
		t.Errorf("the store holds the serials %+v, want the newer one kept", got)
	}
}

func TestFetchKeyListNeedsNoIndexOfTheChannel(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	server := newUpdateServer(t, k, "")
	stamp := timestamp()
	stamp.Indexes = map[string]int64{}
	server.putTimestamp(k.timestamp, stamp)

	if _, err := update.FetchKeyList(t.Context(), server.config(k), newStore()); err != nil {
		t.Errorf("FetchKeyList() error = %v, want the key list alone checked", err)
	}
}

func TestFetchKeyListReportsAFileItCannotFetch(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	for _, path := range []string{update.KeyListPath, update.TimestampPath} {
		server := newUpdateServer(t, k, "")
		server.drop(path)

		_, err := update.FetchKeyList(t.Context(), server.config(k), newStore())

		wantRefused(t, err, "404")
	}
}

func TestFetchKeyListReportsAStoreItCannotUse(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	server := newUpdateServer(t, k, "")
	for name, store := range map[string]*memoryStore{
		"a lookup that fails": {values: map[string]string{}, lookupFail: errPlanted},
		"a save that fails":   {values: map[string]string{}, saveFail: errPlanted},
	} {
		if _, err := update.FetchKeyList(t.Context(), server.config(k), store); err == nil {
			t.Errorf("FetchKeyList() over %s = nil, want the failure of the store", name)
		}
	}
}

func TestFetchKeyListLetsGoOfItsIdleConnections(t *testing.T) {
	t.Parallel()

	k := newKeys(t)
	transport := &closingTransport{Transport: &http.Transport{}}
	config := newUpdateServer(t, k, "").config(k)
	config.Client = &http.Client{Transport: transport}

	if _, err := update.FetchKeyList(context.WithoutCancel(t.Context()), config, newStore()); err != nil {
		t.Fatal(err)
	}
	if transport.closed != 1 {
		t.Errorf("idle connections closed %d times, want once", transport.closed)
	}
}
