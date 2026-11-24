// SPDX-License-Identifier: Apache-2.0

package pluginsettings

import (
	"context"
	"errors"
)

// Store keeps the values an administrator saved for each plugin.
type Store interface {
	// Saved returns every saved value in one read, keyed by plugin id and then by setting key.
	Saved(ctx context.Context) (map[string]map[string]string, error)
	// Change locks plugin id's saved values, hands them to change and saves each value it answers, every one or none.
	Change(ctx context.Context, id string, change func(held map[string]string) (map[string]string, error)) error
}

// ErrNoRecord marks a change for a plugin id no plugin record has.
var ErrNoRecord = errors.New("pluginsettings: no plugin record has this id")
