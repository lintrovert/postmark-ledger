<?php
declare(strict_types=1);

function account_session_rows(PDO $pdo, string $version, string $token): array
{
    $stmt = $pdo->prepare('SELECT s.token_hash,s.expires_at,d.created_at,d.last_seen_at,d.user_agent FROM admin_sessions s LEFT JOIN admin_session_details d ON d.token_hash=s.token_hash WHERE s.auth_version=? AND s.expires_at>UTC_TIMESTAMP() ORDER BY (s.token_hash=?) DESC,s.expires_at DESC,s.token_hash LIMIT 101');
    $stmt->execute([$version, hash('sha256', $token)]);
    return $stmt->fetchAll(PDO::FETCH_ASSOC);
}

function account_session_reference(string $hash, string $version, string $token): string
{
    return hash_hmac('sha256', 'qsl-session:' . $version . ':' . $hash, $token);
}
