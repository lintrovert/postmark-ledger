<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/tracking.php';
handle_cors();
header('Cache-Control: no-store');
platform_root_only();
try {
    $db=platform_db();
    if ($_SERVER['REQUEST_METHOD']==='PUT') tracking_save_settings($db,read_json());
    elseif ($_SERVER['REQUEST_METHOD']!=='GET') json_response(['error'=>'不支持的操作。'],405);
    $s=tracking_settings($db);
    unset($s['credentials'],$s['id']);
    json_response(['data'=>$s]);
} catch (InvalidArgumentException $e) { json_response(['error'=>$e->getMessage()],422); }
catch (Throwable $e) { json_response(['error'=>'物流设置暂不可用。'],503); }
