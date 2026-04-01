<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
require_once __DIR__ . '/../lib/security-events.php';
handle_cors();
header('Cache-Control: no-store');
if ($_SERVER['REQUEST_METHOD'] !== 'POST') { json_response(['error' => '仅支持 POST。'], 405); }
try {
    $app = app_config()['app'];
    if (empty($app['admin_password_hash'])) { json_response(['error' => '请先通过 install.php 安装管理员账号。'], 503); }
    $pdo = db();
    if (($_GET['action'] ?? '') === 'logout') {
        require_admin();
        $token = $_SERVER['HTTP_X_ADMIN_TOKEN'] ?? '';
        if (strpos($_SERVER['HTTP_AUTHORIZATION'] ?? '', 'Bearer ') === 0) { $token = substr($_SERVER['HTTP_AUTHORIZATION'], 7); }
        $stmt = $pdo->prepare('DELETE FROM admin_sessions WHERE token_hash=?');
        $stmt->execute([hash('sha256', $token)]);
        json_response(['data' => ['logged_out' => true]]);
    }
    $input = read_json();
    $client = hash('sha256', ($_SERVER['REMOTE_ADDR'] ?? '') . ($app['auth_version'] ?? ''));
    $pdo->beginTransaction();
    // Serialize login with password rotation so an old-password login cannot outlive it.
    $account = admin_account($pdo, $app, true);
    $stmt = $pdo->prepare('INSERT IGNORE INTO admin_login_attempts (client_hash) VALUES (?)');
    $stmt->execute([$client]);
    $stmt = $pdo->prepare('SELECT failures,blocked_until FROM admin_login_attempts WHERE client_hash=? FOR UPDATE');
    $stmt->execute([$client]);
    $attempt = $stmt->fetch();
    if ((int) $attempt['blocked_until'] > time()) {
        $pdo->commit();
        header('Retry-After: ' . ((int) $attempt['blocked_until'] - time()));
        json_response(['error' => '登录尝试过多，请稍后再试。'], 429);
    }
    $username = $input['username'] ?? '';
    $password = $input['password'] ?? '';
    $validPassword = is_string($password) && strlen($password) <= 72 && password_verify($password, $account['password_hash']);
    if (!is_string($username) || !hash_equals($app['admin_username'], $username) || !$validPassword) {
        $failures = (int) $attempt['blocked_until'] > 0 ? 1 : (int) $attempt['failures'] + 1;
        $stmt = $pdo->prepare('UPDATE admin_login_attempts SET failures=?,blocked_until=? WHERE client_hash=?');
        $stmt->execute([$failures, $failures >= 5 ? time() + 900 : 0, $client]);
        record_security_event($pdo,$account['install_version'],'login_failed');
        if ($failures >= 5) record_security_event($pdo,$account['install_version'],'login_limited');
        $pdo->commit();
        json_response(['error' => '账号或密码错误。'], 401);
    }
    $pdo->prepare('DELETE FROM admin_login_attempts WHERE client_hash=?')->execute([$client]);
    $pdo->exec('DELETE FROM admin_sessions WHERE expires_at <= UTC_TIMESTAMP()');
    $token = bin2hex(random_bytes(32));
    $pdo->prepare('INSERT INTO admin_sessions (token_hash,auth_version,expires_at) VALUES (?,?,DATE_ADD(UTC_TIMESTAMP(), INTERVAL 8 HOUR))')->execute([hash('sha256', $token), $account['auth_version']]);
    $agent = substr((string) ($_SERVER['HTTP_USER_AGENT'] ?? ''), 0, 1024);
    if (!preg_match('//u', $agent)) $agent = '';
    $agent = preg_replace('/[\x00-\x1F\x7F]/u', ' ', $agent);
    preg_match('/^.{0,255}/us', $agent, $match);
    $pdo->prepare('INSERT INTO admin_session_details (token_hash,created_at,last_seen_at,user_agent) VALUES (?,UTC_TIMESTAMP(),UTC_TIMESTAMP(),?)')
        ->execute([hash('sha256', $token), trim($match[0] ?? '')]);
    record_security_event($pdo,$account['install_version'],'login_success');
    $pdo->commit();
    json_response(['data' => ['token' => $token, 'username' => $app['admin_username']]]);
} catch (Throwable $error) {
    if (isset($pdo) && $pdo->inTransaction()) { $pdo->rollBack(); }
    json_response(['error' => '登录服务暂时不可用，请检查安装状态。'], 503);
}
