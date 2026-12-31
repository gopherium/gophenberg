-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
ALTER TABLE core.content DROP CONSTRAINT content_status_check;
ALTER TABLE core.content ADD CONSTRAINT content_status_check CHECK (
    status IN ('draft', 'pending', 'private', 'scheduled', 'published', 'trash', 'auto-draft')
);

-- +goose Down
DELETE FROM core.content AS p WHERE p.status = 'auto-draft';
ALTER TABLE core.content DROP CONSTRAINT content_status_check;
ALTER TABLE core.content ADD CONSTRAINT content_status_check CHECK (
    status IN ('draft', 'pending', 'private', 'scheduled', 'published', 'trash')
);
