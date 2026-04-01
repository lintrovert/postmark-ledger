CREATE TABLE IF NOT EXISTS qsl_recovery_directory (
    owner VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
    email_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    KEY idx_recovery_email (email_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS qsl_recovery_directory_state (
    id TINYINT PRIMARY KEY,
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
