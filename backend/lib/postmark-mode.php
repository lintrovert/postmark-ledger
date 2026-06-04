<?php
declare(strict_types=1);
function postmark_mode(): bool {return true;}
function postmark_request_guard(): void {
    $site = getenv('POSTMARK_SITE_HOST');
    if ($site !== false && $site !== '') {
        if (($_SERVER['HTTPS'] ?? '') === 'on' && strtolower($_SERVER['HTTP_HOST'] ?? '') === strtolower($site)) return;
        http_response_code(403);
        exit('HTTPS site required');
    }
    if (!in_array($_SERVER['REMOTE_ADDR'] ?? '', ['127.0.0.1','::1'], true)) {
        http_response_code(403);
        exit('Local development only');
    }
}
function postmark_database_allowed(string $host): bool {
    $host = strtolower($host);
    if (getenv('POSTMARK_SITE_HOST')) {
        $target = getenv('POSTMARK_DB_HOST');
        return is_string($target) && $target !== '' && $host === strtolower($target);
    }
    return in_array($host, ['127.0.0.1','localhost','::1'], true);
}
function postmark_local_guard(array $config): void {
    $host=strtolower($config['db']['host']??'');
    if(!postmark_database_allowed($host))throw new RuntimeException('当前环境不允许连接此数据库。');
    if(PHP_SAPI!=='cli')postmark_request_guard();
}
function postmark_permissions(): array {return empty($GLOBALS['platform_tenant'])?array_fill_keys(['cards','gallery','notifications','address'],true):platform_permissions($GLOBALS['platform_tenant']);}
