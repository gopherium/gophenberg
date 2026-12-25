// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/testdb"
)

// lostAnswerWait is how long a connection that lost a write waits for the answer to it.
const lostAnswerWait = 10 * time.Second

// connWithLostWrite is a connection that loses one write, calling onLoss when it does.
type connWithLostWrite struct {
	net.Conn
	writesBeforeLoss int
	onLoss           func()
}

// Write sends data unless it is the write the connection loses, and answers that data was sent either way.
func (conn *connWithLostWrite) Write(data []byte) (int, error) {
	conn.writesBeforeLoss--
	if conn.writesBeforeLoss != -1 {
		return conn.Conn.Write(data)
	}
	_ = conn.SetReadDeadline(time.Now().Add(lostAnswerWait))
	conn.onLoss()
	return len(data), nil
}

// loseWrite makes each session of config lose the write that follows writesBeforeLoss others, calling onLoss.
func loseWrite(config *pgx.ConnConfig, writesBeforeLoss int, onLoss func()) {
	config.AfterNetConnect = func(_ context.Context, _ *pgconn.Config, conn net.Conn) (net.Conn, error) {
		return &connWithLostWrite{Conn: conn, writesBeforeLoss: writesBeforeLoss, onLoss: onLoss}, nil
	}
}

func TestMigratePluginEndsALaterRunWithItsContextWhicheverWriteIsLost(t *testing.T) {
	t.Parallel()

	address := migratedAddress(t)
	database := testdb.Open(t, address)
	files := fstest.MapFS{"00001_create_items.sql": createItemsFile}
	if err := postgres.MigratePlugin(t.Context(), connConfigOf(t, address), notesRun(t, files)); err != nil {
		t.Fatalf("a first MigratePlugin() error = %v, want nil", err)
	}
	files["00002_create_tags.sql"] = createTagsFile
	for writesBeforeLoss := 0; !hasTable(t, database, "plugin_notes__tags"); writesBeforeLoss++ {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		config := connConfigOf(t, address)
		loseWrite(config, writesBeforeLoss, cancel)
		startTime := time.Now()

		err := postgres.MigratePlugin(ctx, config, notesRun(t, files))
		runTime := time.Since(startTime)

		if !errors.Is(err, context.Canceled) || runTime >= lostAnswerWait {
			t.Fatalf("MigratePlugin() whose context ends as write %d is lost error = %v after %v, want %v at once",
				writesBeforeLoss+1, err, runTime, context.Canceled)
		}
	}
}
