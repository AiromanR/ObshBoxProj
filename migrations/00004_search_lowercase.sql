-- +goose Up

DROP INDEX IF EXISTS idx_listings_search;
DROP INDEX IF EXISTS idx_listings_title_trgm;
DROP INDEX IF EXISTS idx_listings_description_trgm;

ALTER TABLE listings DROP COLUMN search_vector;
ALTER TABLE listings ADD COLUMN search_vector TSVECTOR
    GENERATED ALWAYS AS (
        to_tsvector('russian', lower(coalesce(title, '') || ' ' || coalesce(description, '')))
    ) STORED;

CREATE INDEX idx_listings_search ON listings USING GIN (search_vector);
CREATE INDEX idx_listings_title_trgm ON listings USING GIN (lower(title) gin_trgm_ops);
CREATE INDEX idx_listings_description_trgm ON listings USING GIN (lower(description) gin_trgm_ops);

-- +goose Down
DROP INDEX IF EXISTS idx_listings_search;
DROP INDEX IF EXISTS idx_listings_title_trgm;
DROP INDEX IF EXISTS idx_listings_description_trgm;

ALTER TABLE listings DROP COLUMN search_vector;
ALTER TABLE listings ADD COLUMN search_vector TSVECTOR
    GENERATED ALWAYS AS (
        to_tsvector('russian', coalesce(title, '') || ' ' || coalesce(description, ''))
    ) STORED;

CREATE INDEX idx_listings_search ON listings USING GIN (search_vector);
CREATE INDEX idx_listings_title_trgm ON listings USING GIN (title gin_trgm_ops);
CREATE INDEX idx_listings_description_trgm ON listings USING GIN (description gin_trgm_ops);