// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// Deps returns the kit's fakes and the settings of plugin.json in dir.
func Deps(t testing.TB, dir string) sdk.Deps {
	t.Helper()
	return sdk.Deps{
		DB:       NewDB(sdk.Postgres),
		Content:  NewContent(),
		Accounts: NewAccounts(),
		Settings: NewSettings(t, dir),
	}
}
