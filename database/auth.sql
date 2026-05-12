CREATE TABLE IF NOT EXISTS admin_sessions (
    token_hash CHAR(64) PRIMARY KEY,
    auth_version CHAR(64) NOT NULL,
    expires_at DATETIME NOT NULL,
    idle_timeout TINYINT NOT NULL DEFAULT 0,
    KEY idx_session_expiry (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_login_attempts (
    client_hash CHAR(64) PRIMARY KEY,
    failures INT NOT NULL DEFAULT 0,
    blocked_until BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS qsl_admin_accounts (
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
    password_hash VARCHAR(255) NOT NULL,
    email VARCHAR(254) NOT NULL DEFAULT '',
    auth_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_session_details (
    token_hash CHAR(64) PRIMARY KEY,
    created_at DATETIME NOT NULL,
    last_seen_at DATETIME NOT NULL,
    user_agent VARCHAR(255) NOT NULL DEFAULT '',
    CONSTRAINT fk_admin_session_details FOREIGN KEY (token_hash) REFERENCES admin_sessions(token_hash) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
