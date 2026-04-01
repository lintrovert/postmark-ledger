<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli-server') { http_response_code(404); exit; }
require_once __DIR__.'/backend/lib/http-security.php';
qsl_security_headers();
$path = rawurldecode(parse_url($_SERVER['REQUEST_URI'] ?? '/', PHP_URL_PATH) ?: '/');
if ($path === '/') $path = '/index.php';
$php = preg_match('~^/(?:index|install)\.php$|^/backend/api/[a-z][a-z0-9-]*\.php$~D', $path) === 1;
$asset = preg_match('~^/frontend/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9][A-Za-z0-9_.-]*\.(?:html|js|css|svg|png|jpg|jpeg|webp|gif|ico|woff|woff2|ttf)$~D', $path) === 1;
$file = ($php || $asset) ? realpath(__DIR__.$path) : false;
$root = realpath(__DIR__).DIRECTORY_SEPARATOR;
if (!$file || !is_file($file) || strncmp($file, $root, strlen($root)) !== 0) {
    http_response_code(404); header('Content-Type: text/plain; charset=utf-8'); echo 'Not found'; return true;
}
if ($asset) return false;
$_SERVER['SCRIPT_NAME'] = $path;
$_SERVER['PHP_SELF'] = $path;
$_SERVER['SCRIPT_FILENAME'] = $file;
unset($_SERVER['PATH_INFO']);
require $file;
return true;
