<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/units.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有核收权限。'],403);
    $pdo=db();if($_SERVER['REQUEST_METHOD']==='GET'){$unit=unit_find($pdo,$_GET);json_response(['data'=>pool_read($pdo,(int)$unit['letter_id'])]);}
    if($_SERVER['REQUEST_METHOD']!=='POST')json_response(['error'=>'不支持的请求方法。'],405);
    json_response(['data'=>unit_receive($pdo,read_json())]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Unit receipt failed: '.get_class($e));json_response(['error'=>'核收暂不可用，请刷新核对状态。'],503);}
