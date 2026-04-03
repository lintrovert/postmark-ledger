<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
if($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'仅支持读取。'],405);
try{
    $identity=pool_claim();
    if($identity===null)json_response(['data'=>['verified'=>false,'rows'=>[]]]);
    $s=platform_db()->prepare('SELECT payload FROM postmark_pool_shares WHERE participant_id=? ORDER BY updated_at DESC,letter_id DESC');$s->execute([$identity]);
    $rows=[];foreach($s as $row)$rows[]=json_decode($row['payload'],true,32,JSON_THROW_ON_ERROR);
    json_response(['data'=>['verified'=>true,'user_id'=>'P-'.$identity,'rows'=>$rows]]);
}catch(PostmarkConflict $e){json_response(['error'=>$e->getMessage()],409);}
catch(Throwable $e){error_log('Pool account sync failed: '.get_class($e));json_response(['error'=>'拼车记录同步暂不可用，请稍后重试。'],503);}
