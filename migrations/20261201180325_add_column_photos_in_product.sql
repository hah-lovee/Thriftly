-- +goose Up
ALTER TABLE products ADD COLUMN IF NOT EXISTS photos text[] not null default '{}';

-- +goose Down
ALTER TABLE products DROP COLUMN IF EXISTS photos;
