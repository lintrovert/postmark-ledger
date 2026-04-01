CREATE TABLE IF NOT EXISTS admin_email_verifications (
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
    verified_email_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    verified_at DATETIME NULL,
    challenge_email_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    challenge_auth_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    challenge_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    expires_at BIGINT NOT NULL DEFAULT 0,
    failures INT NOT NULL DEFAULT 0,
    sent_at BIGINT NOT NULL DEFAULT 0,
    window_start BIGINT NOT NULL DEFAULT 0,
    sends INT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
