<?php
declare(strict_types=1);

function qsl_security_headers(): void {
    if (PHP_SAPI === 'cli') return;
    ini_set('display_errors', '0');
    ini_set('display_startup_errors', '0');
    header('X-Content-Type-Options: nosniff');
    header('X-Frame-Options: DENY');
    header('Referrer-Policy: no-referrer');
    header("Content-Security-Policy: frame-ancestors 'none'; base-uri 'self'; object-src 'none'");
    header('Cache-Control: no-store');
}

function qsl_http_reject(string $message, int $status): void {
    http_response_code($status);
    header('Content-Type: application/json; charset=utf-8');
    echo json_encode(['error' => $message], JSON_UNESCAPED_UNICODE);
    exit;
}

function qsl_request_limits(): void {
    if (PHP_SAPI === 'cli') return;
    $multipart = stripos($_SERVER['CONTENT_TYPE'] ?? '', 'multipart/form-data') === 0;
    $limit = $multipart ? 10 * 1024 * 1024 : 1024 * 1024;
    $length = (string) ($_SERVER['CONTENT_LENGTH'] ?? '');
    if ($length !== '' && (!ctype_digit($length) || (float) $length > $limit)) {
        qsl_http_reject('请求内容过大。普通请求最多 1MB，图片上传请求最多 10MB。', 413);
    }
}

function qsl_json_input(): array {
    static $data;
    if (isset($data)) return $data;
    $stream = fopen('php://input', 'rb');
    $raw = $stream === false ? false : stream_get_contents($stream, 1024 * 1024 + 1);
    if (is_resource($stream)) fclose($stream);
    if ($raw === false) qsl_http_reject('请求内容无法读取。', 400);
    if (strlen($raw) > 1024 * 1024) qsl_http_reject('请求内容不能超过 1MB。', 413);
    if (trim($raw) === '') return $data = [];
    try { $decoded = json_decode($raw, false, 32, JSON_THROW_ON_ERROR); }
    catch (JsonException $error) { qsl_http_reject('请求体必须是有效 JSON 对象，且嵌套不能超过 32 层。', 400); }
    if (!$decoded instanceof stdClass) qsl_http_reject('请求体必须是 JSON 对象。', 400);
    return $data = json_decode($raw, true, 32, JSON_THROW_ON_ERROR);
}
