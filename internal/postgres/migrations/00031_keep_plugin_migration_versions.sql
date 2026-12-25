-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
ALTER TABLE core.plugins ADD COLUMN migration_version text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE core.plugins DROP COLUMN migration_version;
