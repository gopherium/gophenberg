-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
ALTER TABLE core_plugins ADD COLUMN migration_version TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE core_plugins DROP COLUMN migration_version;
