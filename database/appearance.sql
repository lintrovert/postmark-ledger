CREATE TABLE IF NOT EXISTS qsl_appearance_settings (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    copyright_text VARCHAR(200) NOT NULL DEFAULT '',
    icp_number VARCHAR(100) NOT NULL DEFAULT '',
    police_number VARCHAR(100) NOT NULL DEFAULT '',
    police_url VARCHAR(500) NOT NULL DEFAULT ''
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
