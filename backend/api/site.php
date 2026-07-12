<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
handle_cors();
header('Cache-Control: no-store');
if ($_SERVER['REQUEST_METHOD'] !== 'GET') { json_response(['error' => '仅支持 GET。'], 405); }
$session=($_GET['session']??'')==='1';
if ($session) {
    if (admin_request_token()==='') json_response(['error'=>'请先登录管理员账号。'],401);
    require_admin();
}
$permissions=postmark_permissions();
require_once __DIR__.'/../lib/appearance.php';
try{$footer=appearance_settings();}catch(Throwable $e){$footer=[];error_log('Public footer unavailable: '.get_class($e));}
json_response(['data' => ['product'=>'postmark','footer'=>$footer,'read_only_demo'=>postmark_demo_user($GLOBALS['platform_tenant']??null),'authenticated'=>$session,'site_name'=>app_config()['app']['site_name']??'求戳信管理系统','account_login'=>!empty(app_config()['app']['admin_password_hash']),'mail_enabled'=>!empty(app_config()['mail']['enabled']),'permissions'=>$permissions,'tenant_id'=>$GLOBALS['platform_tenant']['id']??null]]);
