-- SPDX-License-Identifier: Apache-2.0

-- name: ListPluginSettings :many
SELECT plugin_id, key, value
FROM core_plugin_settings;

-- name: FindPluginRecord :one
SELECT p.id FROM core_plugins p WHERE p.id = @id;

-- name: HeldPluginSettings :many
SELECT s.key, s.value FROM core_plugin_settings s WHERE s.plugin_id = @plugin_id;

-- name: SetPluginSettings :exec
INSERT INTO core_plugin_settings (plugin_id, key, value)
SELECT CAST(@plugin_id AS TEXT), changed.key, changed.value
FROM json_each(CAST(@changed_values AS TEXT)) AS changed
WHERE true
ON CONFLICT (plugin_id, key) DO UPDATE SET value = excluded.value;
