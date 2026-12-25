-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
CREATE TABLE plugin_events__reservations (
    event_slug TEXT NOT NULL,
    seats INTEGER NOT NULL CHECK (seats > 0),
    created_at BIGINT NOT NULL
);

CREATE INDEX plugin_events__reservations_event_slug ON plugin_events__reservations (event_slug);

-- +goose Down
DROP TABLE plugin_events__reservations;
