CREATE TABLE IF NOT EXISTS admin_security_events (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    event VARCHAR(40) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    affected_count INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    KEY idx_security_owner_id (install_version,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
