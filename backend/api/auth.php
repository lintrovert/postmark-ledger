<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
require_once __DIR__ . '/../lib/security-events.php';
handle_cors();
header('Cache-Control: no-store');
if ($_SERVER['REQUEST_METHOD'] !== 'POST') { json_response(['error' => '仅支持 POST。'], 405); }
try {
    $app = app_config()['app'];
    if (empty($app['admin_password_hash'])) { json_response(['error' => '请先通过 /install 安装管理员账号。'], 503); }
    $pdo = db();
    $action = $_GET['action'] ?? '';
    if ($action === 'logout') {
        require_admin();
        $token = admin_request_token();
        $stmt = $pdo->prepare('DELETE FROM admin_sessions WHERE token_hash=?');
        $stmt->execute([hash('sha256', $token)]);
        if (!empty($GLOBALS['postmark_cookie_authenticated'])) browser_session_cookie('', 1);
        json_response(['data' => ['logged_out' => true]]);
    }
    if ($action === 'activity' || $action === 'session') {
        require_admin();
        $hash = hash('sha256', admin_request_token());
        if ($action === 'activity') {
            $age = read_json()['age_seconds'] ?? 0;
            if (!is_int($age) || $age < 0 || $age >= POSTMARK_IDLE_SECONDS) json_response(['error'=>'操作时间无效。'],422);
            // Polls and status reads never extend a session. An expired row cannot be revived.
            $update = $pdo->prepare('UPDATE admin_sessions SET expires_at=GREATEST(expires_at,TIMESTAMPADD(SECOND,?,UTC_TIMESTAMP())) WHERE token_hash=? AND idle_timeout=1 AND expires_at>UTC_TIMESTAMP()');
            $update->execute([POSTMARK_IDLE_SECONDS-$age, $hash]);
        }
        $query = $pdo->prepare('SELECT idle_timeout,TIMESTAMPDIFF(SECOND,UTC_TIMESTAMP(),expires_at) AS ttl FROM admin_sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()');
        $query->execute([$hash]);
        $row = $query->fetch();
        if (!$row) json_response(['error'=>'登录已过期，请重新登录。'],401);
        json_response(['data'=>['idle'=>(bool)$row['idle_timeout'],'ttl'=>(int)$row['ttl']]]);
    }
    if ($action !== '') json_response(['error'=>'未知的会话操作。'],400);
    $input = read_json();
    $browser = array_key_exists('remember_browser', $input);
    $remember = $input['remember_browser'] ?? false;
    if ($browser) {
        $scheme = !empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off' ? 'https' : 'http';
        $origin = $_SERVER['HTTP_ORIGIN'] ?? null;
        if ($origin !== null && $origin !== $scheme.'://'.($_SERVER['HTTP_HOST'] ?? '')) json_response(['error'=>'请从本站登录。'],403);
        if (!is_bool($input['remember_browser']) || !str_starts_with(strtolower($_SERVER['CONTENT_TYPE'] ?? ''),'application/json')) json_response(['error'=>'登录选项无效。'],422);
    }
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
    // Clients using the existing bearer-token API keep their fixed eight-hour session.
    $idle = $browser && !$remember;
    $ttl = $browser ? ($remember ? POSTMARK_REMEMBER_SECONDS : POSTMARK_IDLE_SECONDS) : 8 * 3600;
    $pdo->prepare('INSERT INTO admin_sessions (token_hash,auth_version,expires_at,idle_timeout) VALUES (?,?,TIMESTAMPADD(SECOND,?,UTC_TIMESTAMP()),?)')
        ->execute([hash('sha256', $token), $account['auth_version'], $ttl, (int)$idle]);
    $agent = substr((string) ($_SERVER['HTTP_USER_AGENT'] ?? ''), 0, 1024);
    if (!preg_match('//u', $agent)) $agent = '';
    $agent = preg_replace('/[\x00-\x1F\x7F]/u', ' ', $agent);
    preg_match('/^.{0,255}/us', $agent, $match);
    $pdo->prepare('INSERT INTO admin_session_details (token_hash,created_at,last_seen_at,user_agent) VALUES (?,UTC_TIMESTAMP(),UTC_TIMESTAMP(),?)')
        ->execute([hash('sha256', $token), trim($match[0] ?? '')]);
    record_security_event($pdo,$account['install_version'],'login_success');
    $pdo->commit();
    if ($browser) {
        $tenant = $GLOBALS['platform_tenant']['id'] ?? '';
        $credential = ($tenant === '' ? '' : $tenant.'.').$token;
        browser_session_cookie($credential, $remember ? time()+$ttl : 0);
        json_response(['data'=>['browser_session'=>browser_session_id($credential),'idle'=>!$remember,'ttl'=>$ttl,'username'=>$app['admin_username']]]);
    }
    json_response(['data' => ['token' => $token, 'username' => $app['admin_username']]]);
} catch (Throwable $error) {
    if (isset($pdo) && $pdo->inTransaction()) { $pdo->rollBack(); }
    json_response(['error' => '登录服务暂时不可用，请检查安装状态。'], 503);
}
