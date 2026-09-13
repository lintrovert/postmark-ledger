CREATE TABLE IF NOT EXISTS postmark_atlas_review_notes (
 review_id BIGINT UNSIGNED PRIMARY KEY,
 reason_code VARCHAR(24) NOT NULL,
 FOREIGN KEY(review_id) REFERENCES postmark_atlas_reviews(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
