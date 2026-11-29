-- +goose Up
create table shipments (
    id uuid primary key,
    date timestamptz NOT NULL DEFAULT now()
);

create table users (
    id uuid primary key,
    admin bool not null default false
);

create table products (
    id uuid primary key,
    name text not null,
    price_kopecks bigint not null check (price_kopecks > 0),
    production text not null default '',
    description text not null,
    is_sold bool not null default false,
    shipment_id uuid not null references shipments(id)
);

CREate table bookings (
    id uuid primary key,
    product_id uuid not null references products(id),
    user_id uuid not null references users(id),
    status VARCHAR(20) NOT NULL CHECK (status IN ('pending','confirmed','cancelled','rejected', 'expired', 'fulfilled')),
    deadline timestamptz not null
);


create table favorites (
    user_id uuid not null references users(id),
    product_id uuid not null references products(id),
    primary key (user_id, product_id)
);
-- +goose Down
drop table favorites;
DROP table bookings;
drop table products;
drop table users;
drop table shipments;