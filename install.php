<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'&&!in_array($_SERVER['REMOTE_ADDR']??'',['127.0.0.1','::1'],true)){http_response_code(403);exit('Local installation only.');}
require_once __DIR__.'/backend/lib/http-security.php';
qsl_security_headers();
qsl_request_limits();
require_once __DIR__.'/backend/lib/key-integrity.php';
qsl_guard_startup(__DIR__);
header('Cache-Control: no-store');
header('X-Frame-Options: DENY');
header('Referrer-Policy: no-referrer');
$locked = file_exists(__DIR__ . '/backend/install.lock');
$success = false;
$error = '';
$permissionIssues = [];
if (!$locked) {
    require_once __DIR__ . '/backend/lib/installer.php';
    session_name('qsl_install');
    session_start(['cookie_httponly' => true, 'cookie_samesite' => 'Strict', 'cookie_secure' => !empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off']);
    $_SESSION['csrf'] = $_SESSION['csrf'] ?? bin2hex(random_bytes(32));
    if ($_SERVER['REQUEST_METHOD'] === 'POST') {
        try {
            if (!is_string($_POST['csrf'] ?? null) || !hash_equals($_SESSION['csrf'], $_POST['csrf'])) { throw new RuntimeException('页面已失效，请刷新后重试。'); }
            if (!isset($_POST['confirm_install'])) { throw new RuntimeException('请确认安装操作。'); }
            run_install(__DIR__, $_POST);
            $success = true;
            $locked = true;
            session_destroy();
        } catch (Throwable $exception) { $error = $exception->getMessage(); }
    }
    if (!$locked) { $permissionIssues = install_permission_issues(__DIR__); }
}
if ($locked && !$success) { http_response_code(403); }
require __DIR__ . '/frontend/install-view.php';
