// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
)

// serverStopError names the server stop in err, the error of a scheduled backup it cut short, once ctx was canceled.
func serverStopError(ctx context.Context, err error) error {
	if err == nil || !errors.Is(ctx.Err(), context.Canceled) {
		return err
	}
	return fmt.Errorf("the server stopped while the scheduled backup ran, and the backup runs again after the restart, "+
		"so if the host stops the site when nobody visits, have the host's cron call the cron address: %w", err)
}
