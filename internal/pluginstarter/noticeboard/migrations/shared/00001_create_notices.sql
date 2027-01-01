-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
CREATE TABLE plugin_notice_board__notices (
    id TEXT PRIMARY KEY,
    message TEXT NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE INDEX plugin_notice_board__notices_newest ON plugin_notice_board__notices (created_at DESC, id);
