-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
CREATE TABLE core.plugin_settings (
    plugin_id text NOT NULL,
    key text NOT NULL,
    value text NOT NULL,
    CONSTRAINT plugin_settings_pkey PRIMARY KEY (plugin_id, key),
    CONSTRAINT plugin_settings_plugin_id_fkey FOREIGN KEY (plugin_id) REFERENCES core.plugins (id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE core.plugin_settings;
