ALTER TABLE account ALTER COLUMN is_private SET DEFAULT false;
UPDATE account SET is_private = false WHERE is_private IS NULL;
ALTER TABLE account ALTER COLUMN is_private SET NOT NULL;

CREATE INDEX IF NOT EXISTS profile_review_page_idx ON review (account_id, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS profile_rating_page_idx ON film_rating (account_id, updated_at DESC, film_id DESC);
CREATE INDEX IF NOT EXISTS profile_folder_page_idx ON folder_item (folder_id, created_at DESC, film_id DESC);
