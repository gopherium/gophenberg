-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
CREATE TABLE core_plugin_settings (
    plugin_id TEXT NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL,
    CONSTRAINT plugin_settings_pkey PRIMARY KEY (plugin_id, key),
    CONSTRAINT plugin_settings_plugin_id_fkey FOREIGN KEY (plugin_id) REFERENCES core_plugins (id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE core_plugin_settings;
