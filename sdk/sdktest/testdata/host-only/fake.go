// SPDX-License-Identifier: Apache-2.0

package events

import "github.com/gopherium/gophenberg/sdk"

// fakeSettings is a settings reader the plugin builds for itself.
type fakeSettings struct {
	sdk.HostOnly
}
