<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
require_once __DIR__ . '/../lib/email-verification.php';
require_once __DIR__ . '/../lib/security-events.php';
require_once __DIR__ . '/../lib/password-recovery.php';
handle_cors();
header('Cache-Control: no-store');
require_once __DIR__.'/../lib/site-url.php';
$input=$_SERVER['REQUEST_METHOD']==='POST'?read_json():[];
$linkConfirmation=($input['action']??'')==='confirm';
if (!$linkConfirmation) require_admin();
if (empty(app_config()['app']['admin_password_hash'])) json_response(['error' => '请先通过安装器设置管理员账号。'], 409);
if (!in_array($_SERVER['REQUEST_METHOD'], ['GET', 'POST'], true)) json_response(['error' => '仅支持 GET 或 POST。'], 405);
try {
    $pdo = db();
    if($linkConfirmation){
        require_once __DIR__.'/../lib/rate-limit.php';
        postmark_rate_limit($pdo,'email-link-confirm','POST');
    }
    $pdo->beginTransaction();
    $account = admin_account($pdo, app_config()['app'], true);
    if (!$linkConfirmation && !admin_session_valid($pdo, admin_request_token(), $account['auth_version'])) {
        $pdo->rollBack(); json_response(['error' => '登录已过期，请重新登录。'], 401);
    }
    $enabled = !empty(app_config()['mail']['enabled']);
    $state = email_verification_state($pdo, $account, $enabled);
    if ($_SERVER['REQUEST_METHOD'] === 'GET') { $pdo->commit(); json_response(['data' => $state]); }
    $action = $input['action'] ?? '';
    if (!in_array($action, ['send', 'confirm'], true)) throw new InvalidArgumentException('不支持的邮箱验证操作。');
    if ($action === 'send') {
        if ($state['verified']) { $pdo->commit(); json_response(['data' => $state]); }
        if (!$state['can_send']) throw new InvalidArgumentException($state['reason']);
        if ($state['retry_after'] > 0) {
            $pdo->commit(); header('Retry-After: ' . $state['retry_after']);
            json_response(['error' => '验证邮件发送过于频繁，请稍后重试。'], 429);
        }
        $row = email_verification_row($pdo, $account['install_version']);
        $now = time(); $window = (int) ($row['window_start'] ?? 0);
        $sends = (int) ($row['sends'] ?? 0);
        if ($window + 3600 <= $now) { $window = $now; $sends = 0; }
        $code = bin2hex(random_bytes(32)); $hash = hash('sha256', $code);
        $pdo->prepare('INSERT INTO admin_email_verifications (install_version,challenge_email_hash,challenge_auth_version,challenge_hash,expires_at,failures,sent_at,window_start,sends)
            VALUES (?,?,?,?,?,0,?,?,?) ON DUPLICATE KEY UPDATE challenge_email_hash=VALUES(challenge_email_hash),challenge_auth_version=VALUES(challenge_auth_version),challenge_hash=VALUES(challenge_hash),expires_at=VALUES(expires_at),failures=0,sent_at=VALUES(sent_at),window_start=VALUES(window_start),sends=VALUES(sends)')
            ->execute([$account['install_version'], hash('sha256', $account['email']), $account['auth_version'], $hash, $now + 600, $now, $window, $sends + 1]);
        record_security_event($pdo, $account['install_version'], 'email_verification_requested');
        $pdo->commit();
        try {
            require_once __DIR__ . '/../lib/mailer.php';
            $link=website_mail_link('verify-email',['token'=>$code,'tenant'=>$GLOBALS['platform_tenant']['id']??null]);
            send_site_mail($account['email'], (app_config()['app']['site_name'] ?? 'QSL') . ' - 邮箱验证',
                "请打开以下链接，确认这是你的邮箱。链接在 10 分钟内有效，仅可使用一次。\n\n".$link."\n\n如果并非本人申请，可忽略此邮件。");
        } catch (Throwable $error) {
            $pdo->prepare('UPDATE admin_email_verifications SET challenge_hash=NULL,expires_at=0 WHERE install_version=? AND challenge_hash=?')->execute([$account['install_version'], $hash]);
            json_response(['error' => '验证邮件发送失败，请稍后重试或联系管理员检查发信配置。'], 502);
        }
        $account = admin_account($pdo, app_config()['app']);
        json_response(['data' => email_verification_state($pdo, $account, $enabled)]);
    }
    $code = $input['token'] ?? null;
    if (!is_string($code) || !preg_match('/^[a-f0-9]{64}$/D',$code)) throw new InvalidArgumentException('验证链接无效。');
    $row = email_verification_row($pdo, $account['install_version']);
    if (!$state['pending'] || !hash_equals($row['challenge_hash'], hash('sha256', $code))) {
        $pdo->commit(); json_response(['error' => '验证链接无效、已过期或已使用。请回到账号设置重新发送。'], 422);
    }
    $pdo->prepare('UPDATE admin_email_verifications SET verified_email_hash=?,verified_at=UTC_TIMESTAMP(),challenge_hash=NULL,challenge_email_hash=NULL,challenge_auth_version=NULL,expires_at=0,failures=0 WHERE install_version=?')
        ->execute([hash('sha256', $account['email']), $account['install_version']]);
    record_security_event($pdo, $account['install_version'], 'email_verified');
    recovery_directory_set($pdo,$GLOBALS['platform_tenant']['id']??'root',$account);
    $pdo->commit();
    try {require_once __DIR__.'/../lib/pooling.php';pool_claim();}catch(Throwable $error){error_log('Pool identity link deferred: '.get_class($error));}
    json_response(['data' => ['verified'=>true]]);
} catch (InvalidArgumentException $error) {
    if (isset($pdo) && $pdo->inTransaction()) $pdo->rollBack();
    json_response(['error' => $error->getMessage()], 422);
} catch (Throwable $error) {
    if (isset($pdo) && $pdo->inTransaction()) $pdo->rollBack();
    error_log('Email verification failed: ' . get_class($error));
    json_response(['error' => '邮箱验证服务暂不可用，请稍后重试。'], 503);
}
