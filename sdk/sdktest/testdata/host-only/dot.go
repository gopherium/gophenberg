// SPDX-License-Identifier: Apache-2.0

package events

import . "github.com/gopherium/gophenberg/sdk"

// fakeDB is a database share the plugin builds for itself.
type fakeDB struct {
	HostOnly
}

// labels holds a field that takes the seal's name and is not the seal.
type labels struct {
	HostOnly string
}

// label reads the field that takes the seal's name.
var label = labels{}.HostOnly
