-- SPDX-License-Identifier: Apache-2.0

-- name: ListPlugins :many
SELECT id, state, last_error, step
FROM core_plugins;

-- name: ActivatePlugin :exec
INSERT INTO core_plugins (id, state, last_error, step)
VALUES (@id, 'active', '', '')
ON CONFLICT (id) DO UPDATE
SET state = excluded.state,
    last_error = excluded.last_error,
    step = excluded.step;

-- name: PausePlugin :exec
INSERT INTO core_plugins (id, state, last_error, step)
VALUES (@id, 'paused', @last_error, @step)
ON CONFLICT (id) DO UPDATE
SET state = excluded.state,
    last_error = excluded.last_error,
    step = excluded.step;

-- name: ListPluginMigrationVersions :many
SELECT id, migration_version
FROM core_plugins
WHERE migration_version <> '';

-- name: RecordPluginMigrationVersion :exec
INSERT INTO core_plugins (id, state, last_error, step, migration_version)
VALUES (@id, 'active', '', '', @migration_version)
ON CONFLICT (id) DO UPDATE
SET migration_version = excluded.migration_version
WHERE CASE
    WHEN length(core_plugins.migration_version) = length(CAST(core_plugins.migration_version AS BLOB))
        AND substr(core_plugins.migration_version, 1, instr(core_plugins.migration_version, ':') - 1) GLOB '[1-9]*'
        AND printf('%d', substr(core_plugins.migration_version, 1, instr(core_plugins.migration_version, ':') - 1))
            = substr(core_plugins.migration_version, 1, instr(core_plugins.migration_version, ':') - 1)
        AND length(core_plugins.migration_version) - instr(core_plugins.migration_version, ':') = 64
        AND substr(core_plugins.migration_version, instr(core_plugins.migration_version, ':') + 1) NOT GLOB '*[^0-9a-f]*'
        AND length(excluded.migration_version) = length(CAST(excluded.migration_version AS BLOB))
        AND substr(excluded.migration_version, 1, instr(excluded.migration_version, ':') - 1) GLOB '[1-9]*'
        AND printf('%d', substr(excluded.migration_version, 1, instr(excluded.migration_version, ':') - 1))
            = substr(excluded.migration_version, 1, instr(excluded.migration_version, ':') - 1)
        AND length(excluded.migration_version) - instr(excluded.migration_version, ':') = 64
        AND substr(excluded.migration_version, instr(excluded.migration_version, ':') + 1) NOT GLOB '*[^0-9a-f]*'
        THEN CAST(substr(core_plugins.migration_version, 1, instr(core_plugins.migration_version, ':') - 1) AS INTEGER)
            <= CAST(substr(excluded.migration_version, 1, instr(excluded.migration_version, ':') - 1) AS INTEGER)
    ELSE 1
END;
