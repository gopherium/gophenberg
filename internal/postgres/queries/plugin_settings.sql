-- SPDX-License-Identifier: Apache-2.0

-- name: ListPluginSettings :many
SELECT plugin_id, key, value
FROM core.plugin_settings;

-- name: LockPluginRecord :one
SELECT p.id FROM core.plugins p WHERE p.id = @id FOR UPDATE;

-- name: HeldPluginSettings :many
SELECT s.key, s.value FROM core.plugin_settings s WHERE s.plugin_id = @plugin_id;

-- name: SetPluginSettings :exec
INSERT INTO core.plugin_settings (plugin_id, key, value)
SELECT @plugin_id::text, unnest(@keys::text []), unnest(@changed_values::text [])
ON CONFLICT (plugin_id, key) DO UPDATE SET value = excluded.value;
