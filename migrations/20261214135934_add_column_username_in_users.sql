-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS username text null;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS username;
