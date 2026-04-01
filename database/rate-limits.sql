CREATE TABLE IF NOT EXISTS postmark_request_limits (
 client_hash CHAR(64) NOT NULL PRIMARY KEY,
 window_start BIGINT NOT NULL,
 attempts INT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
