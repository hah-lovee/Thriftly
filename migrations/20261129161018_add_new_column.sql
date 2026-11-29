-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS telegram_id bigint unique not null;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS telegram_id;
