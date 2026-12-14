-- +goose Up
CREATE UNIQUE INDEX uq_bookings_product_active
    ON bookings (product_id)
    WHERE status IN ('pending', 'confirmed');

CREATE INDEX bookings_product_id_idx ON bookings (product_id);
CREATE INDEX bookings_user_id_idx ON bookings (user_id);

-- +goose Down
DROP INDEX IF EXISTS bookings_user_id_idx; 
DROP INDEX IF EXISTS bookings_product_id_idx;
DROP INDEX IF EXISTS uq_bookings_product_active;
