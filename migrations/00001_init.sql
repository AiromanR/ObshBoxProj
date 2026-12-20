-- +goose Up

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TYPE user_role AS ENUM ('user', 'moderator', 'admin');
CREATE TYPE deal_type AS ENUM ('sale', 'free', 'barter', 'rent');
CREATE TYPE listing_status AS ENUM ('active', 'reserved', 'completed', 'removed');
CREATE TYPE request_status AS ENUM ('pending', 'approved', 'rejected');

CREATE TABLE dormitories (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(150) NOT NULL,
    address     VARCHAR(255) NOT NULL,
    university  VARCHAR(200) NOT NULL,
    photo_url   VARCHAR(500),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id                   BIGSERIAL PRIMARY KEY,
    vk_id                BIGINT NOT NULL UNIQUE,
    full_name            VARCHAR(150) NOT NULL,
    avatar_url           VARCHAR(500),
    role                 user_role NOT NULL DEFAULT 'user',
    default_dormitory_id BIGINT REFERENCES dormitories(id) ON DELETE SET NULL,
    dorm_popup_shown     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE dormitory_requests (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name          VARCHAR(150) NOT NULL,
    address       VARCHAR(255) NOT NULL,
    university    VARCHAR(200) NOT NULL,
    photo_url     VARCHAR(500),
    status        request_status NOT NULL DEFAULT 'pending',
    admin_comment TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reviewed_at   TIMESTAMPTZ
);

CREATE TABLE categories (
    id    SERIAL PRIMARY KEY,
    name  VARCHAR(100) NOT NULL UNIQUE,
    slug  VARCHAR(100) NOT NULL UNIQUE
);

CREATE TABLE listings (
    id            BIGSERIAL PRIMARY KEY,
    author_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    dormitory_id  BIGINT NOT NULL REFERENCES dormitories(id) ON DELETE CASCADE,
    category_id   INT NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    title         VARCHAR(150) NOT NULL,
    description   TEXT NOT NULL,
    deal_type     deal_type NOT NULL,
    price         NUMERIC(10, 2) CHECK (price >= 0),
    status        listing_status NOT NULL DEFAULT 'active',
    search_vector TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('russian', coalesce(title, '') || ' ' || coalesce(description, ''))
    ) STORED,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE listing_photos (
    id          BIGSERIAL PRIMARY KEY,
    listing_id  BIGINT NOT NULL REFERENCES listings(id) ON DELETE CASCADE,
    file_path   VARCHAR(500) NOT NULL,
    sort_order  SMALLINT NOT NULL DEFAULT 0
);

CREATE TABLE notifications (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    message     TEXT NOT NULL,
    is_read     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_listings_search ON listings USING GIN (search_vector);
CREATE INDEX idx_listings_dormitory_status ON listings (dormitory_id, status);
CREATE INDEX idx_listings_category ON listings (category_id);
CREATE INDEX idx_listings_author ON listings (author_id);
CREATE INDEX idx_listings_price ON listings (price);
CREATE INDEX idx_notifications_user_unread ON notifications (user_id, is_read);

-- +goose Down
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS listing_photos;
DROP TABLE IF EXISTS listings;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS dormitory_requests;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS dormitories;
DROP TYPE IF EXISTS request_status;
DROP TYPE IF EXISTS listing_status;
DROP TYPE IF EXISTS deal_type;
DROP TYPE IF EXISTS user_role;