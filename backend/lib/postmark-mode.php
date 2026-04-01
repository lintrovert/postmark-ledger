<?php
declare(strict_types=1);
function postmark_mode(): bool {return true;}
function postmark_local_guard(array $config): void {
    $host=strtolower($config['db']['host']??'');
    if(!in_array($host,['127.0.0.1','localhost','::1'],true))throw new RuntimeException('求戳信开发环境只允许本地数据库，已拒绝外部连接。');
    if(PHP_SAPI!=='cli'&&!in_array($_SERVER['REMOTE_ADDR']??'',['127.0.0.1','::1'],true)){http_response_code(403);exit('Local development only');}
}
function postmark_permissions(): array {return empty($GLOBALS['platform_tenant'])?array_fill_keys(['cards','gallery','notifications','address'],true):platform_permissions($GLOBALS['platform_tenant']);}
