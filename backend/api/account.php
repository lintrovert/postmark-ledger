<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
require_once __DIR__ . '/../lib/email-verification.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();
try {
    if ($_SERVER['REQUEST_METHOD'] === 'PUT') {
        $input = read_json();
        $address=validate_return_address($input['return_address']??'');db()->prepare('INSERT INTO qsl_owner_settings(id,return_address) VALUES(1,?) ON DUPLICATE KEY UPDATE return_address=VALUES(return_address)')->execute([$address]);
    } elseif ($_SERVER['REQUEST_METHOD'] !== 'GET') {
        json_response(['error' => '不支持的请求方法。'], 405);
    }
    $app = app_config()['app'];
    $editable = !empty($app['admin_password_hash']);
    $account = $editable ? admin_account(db(), $app) : null;
    $email = $editable ? $account['email'] : ($app['admin_email'] ?? '');
    json_response(['data' => ['username' => $app['admin_username'] ?? '管理员', 'email' => $email, 'credentials_editable' => $editable, 'return_address'=>db()->query('SELECT return_address FROM qsl_owner_settings WHERE id=1')->fetchColumn()?:'',
        'email_verification' => $editable ? email_verification_state(db(), $account, !empty(app_config()['mail']['enabled'])) : null]]);
} catch (InvalidArgumentException $error) { json_response(['error' => $error->getMessage()], 422); }
catch (Throwable $error) { error_log('Account settings error: ' . get_class($error)); json_response(['error' => '账号设置暂时无法读写。'], 500); }
