<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
require_once __DIR__ . '/../lib/account-sessions.php';
require_once __DIR__ . '/../lib/security-events.php';
require_once __DIR__ . '/../lib/email-verification.php';
require_once __DIR__ . '/../lib/password-recovery.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();
if ($_SERVER['REQUEST_METHOD'] !== 'POST') json_response(['error' => '仅支持 POST。'], 405);
if (empty(app_config()['app']['admin_password_hash'])) json_response(['error' => '请先通过安装器设置管理员账号。'], 409);
try {
    $input = read_json();
    $action = $input['action'] ?? '';
    if (!in_array($action, ['email', 'password', 'revoke_others', 'revoke_session'], true)) throw new InvalidArgumentException('不支持的账号操作。');
    if ($action === 'revoke_session' && (!is_string($input['session_id'] ?? null) || !preg_match('/^[a-f0-9]{64}$/D', $input['session_id']))) throw new InvalidArgumentException('会话标识无效，请刷新列表。');
    $current = $input['current_password'] ?? null;
    if (!is_string($current) || $current === '' || strlen($current) > 72 || strpos($current, "\0") !== false) throw new InvalidArgumentException('请填写当前密码。');
    if ($action === 'email') {
        $email = $input['email'] ?? null;
        if (!is_string($email)) throw new InvalidArgumentException('邮箱格式不正确。');
        $email = trim($email);
        if (strlen($email) > 254 || ($email !== '' && !filter_var($email, FILTER_VALIDATE_EMAIL))) throw new InvalidArgumentException('邮箱格式不正确。');
    } elseif ($action === 'password') {
        $password = $input['new_password'] ?? null;
        $confirmation = $input['new_password_confirm'] ?? null;
        if (!qsl_password_valid($password)) throw new InvalidArgumentException(QSL_PASSWORD_RULE);
        if (!is_string($confirmation) || !hash_equals($password, $confirmation)) throw new InvalidArgumentException('两次新密码不一致。');
    }
    $pdo = db(); $pdo->beginTransaction();
    $account = admin_account($pdo, app_config()['app'], true);
    if (!admin_session_valid($pdo, admin_request_token(), $account['auth_version'])) {
        $pdo->rollBack(); json_response(['error' => '登录已过期，请重新登录。'], 401);
    }
    $key = hash('sha256', 'account-change:' . $account['install_version']);
    $pdo->prepare('INSERT IGNORE INTO admin_login_attempts (client_hash) VALUES (?)')->execute([$key]);
    $stmt = $pdo->prepare('SELECT failures,blocked_until FROM admin_login_attempts WHERE client_hash=? FOR UPDATE'); $stmt->execute([$key]);
    $attempt = $stmt->fetch();
    if ((int) $attempt['blocked_until'] > time()) {
        $pdo->commit(); header('Retry-After: ' . ((int) $attempt['blocked_until'] - time()));
        json_response(['error' => '当前密码验证失败过多，请稍后再试。'], 429);
    }
    if (!password_verify($current, $account['password_hash'])) {
        $failures = (int) $attempt['blocked_until'] > 0 ? 1 : (int) $attempt['failures'] + 1;
        $pdo->prepare('UPDATE admin_login_attempts SET failures=?,blocked_until=? WHERE client_hash=?')->execute([$failures, $failures >= 5 ? time() + 900 : 0, $key]);
        record_security_event($pdo,$account['install_version'],'password_check_failed');
        if ($failures >= 5) record_security_event($pdo,$account['install_version'],'password_check_limited');
        $pdo->commit(); json_response(['error' => '当前密码不正确。'], 422);
    }
    $revoked = 0;
    if ($action === 'revoke_session') {
        $target = null;
        foreach (array_slice(account_session_rows($pdo, $account['auth_version'], admin_request_token()), 0, 100) as $row) {
            if (hash_equals(account_session_reference($row['token_hash'], $account['auth_version'], admin_request_token()), $input['session_id'])) $target = $row['token_hash'];
        }
        if ($target === null) throw new InvalidArgumentException('会话不存在、已过期或列表已变化，请刷新后重试。');
        if (hash_equals(hash('sha256', admin_request_token()), $target)) throw new InvalidArgumentException('不能在此退出本次登录，请使用导航栏退出登录。');
        $stmt = $pdo->prepare('DELETE FROM admin_sessions WHERE token_hash=? AND auth_version=? AND expires_at>UTC_TIMESTAMP()');
        $stmt->execute([$target, $account['auth_version']]);
        $revoked = $stmt->rowCount();
    } elseif ($action === 'revoke_others') {
        $stmt = $pdo->prepare('DELETE FROM admin_sessions WHERE auth_version=? AND token_hash<>? AND expires_at>UTC_TIMESTAMP()');
        $stmt->execute([$account['auth_version'], hash('sha256', admin_request_token())]);
        $revoked = $stmt->rowCount();
    } elseif ($action === 'password') {
        if (password_verify($password, $account['password_hash'])) throw new InvalidArgumentException('新密码不能与当前密码相同。');
        $version = bin2hex(random_bytes(32));
        $pdo->prepare('UPDATE qsl_admin_accounts SET password_hash=?,auth_version=? WHERE install_version=?')
            ->execute([password_hash($password, PASSWORD_DEFAULT), $version, $account['install_version']]);
        $pdo->prepare('DELETE FROM admin_sessions WHERE auth_version=?')->execute([$account['auth_version']]);
        invalidate_email_verification($pdo, $account['install_version'], false);
        recovery_invalidate($pdo, $GLOBALS['platform_tenant']['id'] ?? 'root');
    } else {
        $pdo->prepare('UPDATE qsl_admin_accounts SET email=? WHERE install_version=?')->execute([$email, $account['install_version']]);
        if ($email !== $account['email']) invalidate_email_verification($pdo, $account['install_version'], true);
        if ($email !== $account['email']) recovery_invalidate($pdo, $GLOBALS['platform_tenant']['id'] ?? 'root');
        if ($email !== $account['email']) recovery_directory_set($pdo, $GLOBALS['platform_tenant']['id'] ?? 'root', null);
    }
    $pdo->prepare('DELETE FROM admin_login_attempts WHERE client_hash=?')->execute([$key]);
    record_security_event($pdo,$account['install_version'],['email'=>'email_changed','password'=>'password_changed','revoke_session'=>'session_revoked','revoke_others'=>'sessions_revoked'][$action],$revoked);
    $pdo->commit();
    json_response(['data' => ['reauthenticate' => $action === 'password', 'email' => $action === 'email' ? $email : $account['email'], 'revoked_sessions' => $revoked]]);
} catch (InvalidArgumentException $error) {
    if (isset($pdo) && $pdo->inTransaction()) $pdo->rollBack();
    json_response(['error' => $error->getMessage()], 422);
} catch (Throwable $error) {
    if (isset($pdo) && $pdo->inTransaction()) $pdo->rollBack();
    error_log('Account security update failed: ' . get_class($error));
    json_response(['error' => '账号资料暂时无法更新，请稍后重试。'], 503);
}
