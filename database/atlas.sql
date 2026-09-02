CREATE TABLE IF NOT EXISTS postmark_destinations (
 letter_id BIGINT UNSIGNED PRIMARY KEY,scope VARCHAR(16) NOT NULL,country VARCHAR(100) NOT NULL DEFAULT '',
 FOREIGN KEY(letter_id) REFERENCES postmark_letters(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS postmark_atlas (
 id CHAR(32) PRIMARY KEY, owner_id VARCHAR(32) NOT NULL, revision INT UNSIGNED NOT NULL DEFAULT 1,
 visibility VARCHAR(10) NOT NULL DEFAULT 'private', scope VARCHAR(16) NOT NULL,
 country VARCHAR(100) NOT NULL,province VARCHAR(6) NOT NULL,city VARCHAR(6) NOT NULL,district VARCHAR(6) NOT NULL,
 office_kind VARCHAR(60) NOT NULL,office_name VARCHAR(160) NOT NULL,address VARCHAR(500) NOT NULL,postal_code VARCHAR(20) NOT NULL,
 stamp_name VARCHAR(160) NOT NULL,stamp_no VARCHAR(60) NOT NULL,stamp_kind VARCHAR(60) NOT NULL,device VARCHAR(60) NOT NULL,
 upper_ring VARCHAR(180) NOT NULL,lower_ring VARCHAR(180) NOT NULL,longitude DECIMAL(10,6),latitude DECIMAL(9,6),
 photo MEDIUMBLOB, thumbnail MEDIUMBLOB, updated_at DATETIME NOT NULL,
 KEY atlas_area(scope,province,city,district),KEY atlas_type(stamp_kind,device),KEY atlas_visibility(visibility,updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS postmark_atlas_shared LIKE postmark_atlas;

CREATE TABLE IF NOT EXISTS postmark_atlas_policy (
 id TINYINT PRIMARY KEY,guest_open TINYINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS postmark_atlas_reviews (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,stamp_id CHAR(32) NOT NULL,revision INT UNSIGNED NOT NULL,
 actor VARCHAR(32) NOT NULL,review_source VARCHAR(16) NOT NULL,decision VARCHAR(16) NOT NULL,created_at DATETIME NOT NULL,
 KEY atlas_review_version(stamp_id,revision)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
