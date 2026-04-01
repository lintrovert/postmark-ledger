<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require __DIR__.'/../lib/rate-limit.php';
handle_cors(); header('Cache-Control: no-store');
try {
    $pdo=platform_db();
    if ($_SERVER['REQUEST_METHOD']==='GET') json_response(['data'=>['registration_open'=>(bool)$pdo->query('SELECT registration_open FROM qsl_platform_settings WHERE id=1')->fetchColumn()]]);
    if ($_SERVER['REQUEST_METHOD']!=='POST') json_response(['error'=>'仅支持 GET 或 POST。'],405);
    postmark_rate_limit($pdo,'platform-register','POST');
    json_response(['data'=>platform_registration(read_json())],201);
} catch (InvalidArgumentException $e) {json_response(['error'=>$e->getMessage()],422);}
catch (Throwable $e) {json_response(['error'=>'账号开通未完成，请联系管理员检查数据库权限。请勿重复注册。'],503);}
