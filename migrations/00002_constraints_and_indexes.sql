-- +goose Up

ALTER TABLE listings
    ADD CONSTRAINT chk_listings_price_by_deal_type CHECK (
        (deal_type IN ('sale', 'rent') AND price IS NOT NULL AND price > 0)
        OR (deal_type IN ('free', 'barter') AND price IS NULL)
    );

CREATE INDEX idx_listings_title_trgm ON listings USING GIN (title gin_trgm_ops);
CREATE INDEX idx_listings_description_trgm ON listings USING GIN (description gin_trgm_ops);

CREATE INDEX idx_listings_status_created_at ON listings (status, created_at DESC);

CREATE UNIQUE INDEX uq_listing_photos_listing_sort ON listing_photos (listing_id, sort_order);

CREATE UNIQUE INDEX uq_dorm_requests_pending
    ON dormitory_requests (user_id, lower(name), lower(address))
    WHERE status = 'pending';

CREATE INDEX idx_dorm_requests_status_created ON dormitory_requests (status, created_at DESC);
CREATE INDEX idx_notifications_user_created ON notifications (user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_notifications_user_created;
DROP INDEX IF EXISTS idx_dorm_requests_status_created;
DROP INDEX IF EXISTS uq_dorm_requests_pending;
DROP INDEX IF EXISTS uq_listing_photos_listing_sort;
DROP INDEX IF EXISTS idx_listings_status_created_at;
DROP INDEX IF EXISTS idx_listings_description_trgm;
DROP INDEX IF EXISTS idx_listings_title_trgm;
ALTER TABLE listings DROP CONSTRAINT IF EXISTS chk_listings_price_by_deal_type;