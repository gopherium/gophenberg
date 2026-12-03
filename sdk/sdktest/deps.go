// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// unreachableDatabaseURL is a database address no database answers at.
const unreachableDatabaseURL = "postgres://postgres@192.0.2.1:5432/none"

// Deps returns the kit's fakes, the settings of plugin.json in dir and a database address no database answers at.
func Deps(t testing.TB, dir string) sdk.Deps {
	t.Helper()
	return sdk.Deps{
		DatabaseURL: unreachableDatabaseURL,
		DB:          NewDB(sdk.Postgres),
		Content:     NewContent(),
		Accounts:    NewAccounts(),
		Settings:    NewSettings(t, dir),
	}
}
