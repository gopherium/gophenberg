-- SPDX-License-Identifier: Apache-2.0

-- name: ListPlugins :many
SELECT id, state, last_error, step
FROM core.plugins;

-- name: ActivatePlugin :exec
INSERT INTO core.plugins (id, state, last_error, step)
VALUES (@id, 'active', '', '')
ON CONFLICT (id) DO UPDATE
SET state = excluded.state,
    last_error = excluded.last_error,
    step = excluded.step;

-- name: PausePlugin :exec
INSERT INTO core.plugins (id, state, last_error, step)
VALUES (@id, 'paused', @last_error, @step)
ON CONFLICT (id) DO UPDATE
SET state = excluded.state,
    last_error = excluded.last_error,
    step = excluded.step;

-- name: ListPluginMigrationVersions :many
SELECT id, migration_version
FROM core.plugins
WHERE migration_version <> '';

-- name: RecordPluginMigrationVersion :exec
INSERT INTO core.plugins AS recorded (id, state, last_error, step, migration_version)
VALUES (@id, 'active', '', '', @migration_version)
ON CONFLICT (id) DO UPDATE
SET migration_version = excluded.migration_version
WHERE CASE
    WHEN recorded.migration_version ~ '^[1-9][0-9]{0,18}:[0-9a-f]{64}$'
        AND excluded.migration_version ~ '^[1-9][0-9]{0,18}:[0-9a-f]{64}$'
        THEN split_part(recorded.migration_version, ':', 1)::numeric > 9223372036854775807
            OR split_part(recorded.migration_version, ':', 1)::numeric
                <= split_part(excluded.migration_version, ':', 1)::numeric
    ELSE true
END;
