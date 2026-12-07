// SPDX-License-Identifier: Apache-2.0

package events

import gsdk "github.com/gopherium/gophenberg/sdk"

// fakeAccounts is an account reader the plugin builds for itself.
type fakeAccounts struct {
	gsdk.HostOnly
}

// seal is a value of the seal the site embeds.
var seal = gsdk.HostOnly{}
