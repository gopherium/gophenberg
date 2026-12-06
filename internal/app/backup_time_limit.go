// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/gopherium/framework/gonsole"
)

// timeLimitError names the time limit setting in err, or in ctx's error for a nil err, once ctx passed its deadline.
func timeLimitError(ctx context.Context, names gonsole.Env, err error) error {
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("the scheduled backup ran past %s, so raise it for a large file: %w",
		names.Key("SQLITE_BACKUP_TIME_LIMIT"), cmp.Or(err, ctx.Err()))
}
