CREATE TABLE IF NOT EXISTS qsl_platform_audit (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    actor VARCHAR(32) NOT NULL,
    action VARCHAR(32) NOT NULL,
    target VARCHAR(64) NOT NULL,
    details TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    KEY idx_audit_action (action, id),
    KEY idx_audit_actor (actor, id),
    KEY idx_audit_target (target, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
