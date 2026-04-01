<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
require_once __DIR__ . '/../lib/account-sessions.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();
if ($_SERVER['REQUEST_METHOD'] !== 'GET') json_response(['error' => '仅支持 GET。'], 405);
if (empty(app_config()['app']['admin_password_hash'])) json_response(['error' => '当前模式不支持登录会话管理。'], 409);
try {
    $pdo = db(); $pdo->beginTransaction();
    $account = admin_account($pdo, app_config()['app'], true);
    $token = admin_request_token();
    if (!admin_session_valid($pdo, $token, $account['auth_version'])) {
        $pdo->rollBack(); json_response(['error' => '登录已过期，请重新登录。'], 401);
    }
    $rows = account_session_rows($pdo, $account['auth_version'], $token);
    $sessions = [];
    foreach (array_slice($rows, 0, 100) as $row) {
        $sessions[] = ['id' => account_session_reference($row['token_hash'], $account['auth_version'], $token),
            'current' => hash_equals(hash('sha256', $token), $row['token_hash']),
            'expires_at' => str_replace(' ', 'T', $row['expires_at']) . 'Z',
            'created_at' => $row['created_at'] === null ? null : str_replace(' ', 'T', $row['created_at']) . 'Z',
            'last_seen_at' => $row['last_seen_at'] === null ? null : str_replace(' ', 'T', $row['last_seen_at']) . 'Z',
            'user_agent' => $row['user_agent'] ?? ''];
    }
    $pdo->commit();
    json_response(['data' => ['sessions' => $sessions, 'has_more' => count($rows) > 100]]);
} catch (Throwable $error) {
    if (isset($pdo) && $pdo->inTransaction()) $pdo->rollBack();
    error_log('Account sessions read failed: ' . get_class($error));
    json_response(['error' => '登录会话暂时无法读取，请稍后重试。'], 503);
}
