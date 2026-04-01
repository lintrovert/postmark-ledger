<?php
declare(strict_types=1);

function email_verification_row(PDO $pdo, string $owner): array
{
    $stmt = $pdo->prepare('SELECT * FROM admin_email_verifications WHERE install_version=?');
    $stmt->execute([$owner]);
    return $stmt->fetch(PDO::FETCH_ASSOC) ?: [];
}

function email_verification_state(PDO $pdo, array $account, bool $mailEnabled): array
{
    $row = email_verification_row($pdo, $account['install_version']);
    $emailHash = hash('sha256', $account['email']);
    $verified = $account['email'] !== '' && !empty($row['verified_at']) && hash_equals($row['verified_email_hash'] ?? '', $emailHash);
    $retry = max(0, (int) ($row['sent_at'] ?? 0) + 60 - time());
    if ((int) ($row['sends'] ?? 0) >= 5) $retry = max($retry, (int) $row['window_start'] + 3600 - time());
    $pending = !empty($row['challenge_hash']) && (int) $row['expires_at'] > time()
        && hash_equals($row['challenge_email_hash'] ?? '', $emailHash)
        && hash_equals($row['challenge_auth_version'] ?? '', $account['auth_version']);
    return ['email' => $account['email'], 'verified' => $verified,
        'verified_at' => $verified ? str_replace(' ', 'T', $row['verified_at']) . 'Z' : null,
        'pending' => $pending, 'retry_after' => $retry,
        'can_send' => $mailEnabled && !$verified && filter_var($account['email'], FILTER_VALIDATE_EMAIL) !== false,
        'reason' => !$mailEnabled ? '本站未启用邮件发送，请联系系统管理员。' : ($account['email'] === '' ? '请先保存管理员邮箱。' : '')];
}

function invalidate_email_verification(PDO $pdo, string $owner, bool $clearVerified): void
{
    if (!$pdo->inTransaction()) throw new LogicException('Transaction required');
    $pdo->prepare('UPDATE admin_email_verifications SET challenge_hash=NULL,challenge_email_hash=NULL,challenge_auth_version=NULL,expires_at=0,failures=0'
        . ($clearVerified ? ',verified_email_hash=NULL,verified_at=NULL' : '') . ' WHERE install_version=?')->execute([$owner]);
}
