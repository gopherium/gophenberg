// SPDX-License-Identifier: Apache-2.0

// Package pluginsettingstest holds the cases every plugin settings store passes and a store in memory that passes them.
package pluginsettingstest

import (
	"context"
	"testing"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
)

// Stores is one fresh store under test and a way to add a plugin record beside it.
type Stores struct {
	Store     pluginsettings.Store
	AddRecord func(ctx context.Context, id string) error
}

// Factory returns fresh stores for one case.
type Factory func(t *testing.T) Stores

// Case is one named check every plugin settings store passes.
type Case struct {
	Name string
	Run  func(t *testing.T, s Stores)
}

// Cases returns every check a plugin settings store passes.
func Cases() []Case {
	return storeCases
}

// Run runs every case against fresh stores from fresh, each in parallel.
func Run(t *testing.T, fresh Factory) {
	t.Helper()
	for _, c := range Cases() {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			c.Run(t, fresh(t))
		})
	}
}
