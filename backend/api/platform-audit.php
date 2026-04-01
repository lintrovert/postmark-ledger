<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
handle_cors();
header('Cache-Control: no-store');
platform_root_only();
if ($_SERVER['REQUEST_METHOD']!=='GET') json_response(['error'=>'仅支持 GET。'],405);
try {
    json_response(['data'=>platform_audit_page(platform_db(),$_GET)]);
} catch (InvalidArgumentException $error) {
    json_response(['error'=>$error->getMessage()],422);
} catch (Throwable $error) {
    error_log('Platform audit read failed: '.get_class($error));
    json_response(['error'=>'无法读取操作记录，请检查本站数据库连接和审计表读取权限。'],503);
}
