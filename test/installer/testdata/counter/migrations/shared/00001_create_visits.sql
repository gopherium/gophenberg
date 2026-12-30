-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
CREATE TABLE plugin_counter__visits (
    visited_at BIGINT NOT NULL
);

-- +goose Down
DROP TABLE plugin_counter__visits;
