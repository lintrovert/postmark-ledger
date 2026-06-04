CREATE TABLE IF NOT EXISTS postmark_dispatch_batches (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,batch_no VARCHAR(32) NOT NULL UNIQUE,
 participant_id CHAR(32) NOT NULL,display_name VARCHAR(128) NOT NULL,email VARCHAR(254) NOT NULL,return_address TEXT NOT NULL,
 carrier VARCHAR(20) NOT NULL DEFAULT 'china-post',
 status VARCHAR(16) NOT NULL DEFAULT 'draft',sent_date DATE NULL,tracking_number VARCHAR(128) NOT NULL DEFAULT '',
 revision INT UNSIGNED NOT NULL DEFAULT 1,public_token CHAR(32) NOT NULL UNIQUE,delivered_date DATE NULL,created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 KEY dispatch_participant(participant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS postmark_dispatch_entries (
 unit_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,batch_id BIGINT UNSIGNED NOT NULL,
 FOREIGN KEY(unit_id) REFERENCES postmark_units(id),
 FOREIGN KEY(batch_id) REFERENCES postmark_dispatch_batches(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
