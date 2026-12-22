-- 独立版个人偏好，建在平台库。使用账号及安装版本隔离重新开通的账号。
CREATE TABLE IF NOT EXISTS postmark_preferences (
    owner VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    theme VARCHAR(16) NOT NULL DEFAULT 'system',
    language VARCHAR(16) NOT NULL DEFAULT 'zh-CN',
    display_name VARCHAR(32) NOT NULL DEFAULT '',
    PRIMARY KEY (owner, install_version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
