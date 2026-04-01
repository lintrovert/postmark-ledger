<?php

declare(strict_types=1);

require __DIR__ . '/../lib/bootstrap.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();

try {
    if ($_SERVER['REQUEST_METHOD'] === 'GET') {
        json_response(['data' => ['return_address' => owner_return_address()]]);
    }
    if ($_SERVER['REQUEST_METHOD'] === 'PUT') {
        $data = read_json();
        if (!array_key_exists('return_address', $data)) {
            json_response(['error' => '缺少回邮地址字段。'], 422);
        }
        $address = validate_return_address($data['return_address']);
        $stmt = db()->prepare('INSERT INTO qsl_owner_settings (id, return_address) VALUES (1, ?) ON DUPLICATE KEY UPDATE return_address = VALUES(return_address)');
        $stmt->execute([$address]);
        json_response(['data' => ['return_address' => $address]]);
    }
    json_response(['error' => '不支持的请求方法。'], 405);
} catch (Throwable $error) {
    error_log((string) $error);
    json_response(['error' => '无法读取或保存户主设置，请检查数据库连接及读写权限。'], 500);
}
