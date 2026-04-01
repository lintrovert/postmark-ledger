CREATE TABLE IF NOT EXISTS qsl_password_resets (
    owner VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    auth_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    email_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    token_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    expires_at BIGINT NOT NULL DEFAULT 0,
    failures INT NOT NULL DEFAULT 0,
    requested_at BIGINT NOT NULL DEFAULT 0,
    window_start BIGINT NOT NULL DEFAULT 0,
    requests INT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS qsl_recovery_mail (
    owner VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    kind VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    auth_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    email_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    token_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    envelope LONGTEXT NOT NULL,
    expires_at BIGINT NOT NULL,
    next_attempt BIGINT NOT NULL,
    attempts INT NOT NULL DEFAULT 0,
    PRIMARY KEY (owner,kind),
    KEY idx_recovery_due (next_attempt)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS qsl_recovery_limits (
    client_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
    window_start BIGINT NOT NULL,
    attempts INT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
