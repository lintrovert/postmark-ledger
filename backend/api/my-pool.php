<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
if(!in_array($_SERVER['REQUEST_METHOD'],['GET','PUT'],true))json_response(['error'=>'仅支持 GET 或 PUT。'],405);
try{
    $identity=pool_claim();
    if($identity===null){if($_SERVER['REQUEST_METHOD']==='PUT')json_response(['error'=>'请先验证账号邮箱。'],403);json_response(['data'=>['verified'=>false,'rows'=>[]]]);}
    if($_SERVER['REQUEST_METHOD']==='PUT'){require_once __DIR__.'/../lib/participant-edit.php';participant_update($identity,read_json());}
    $s=platform_db()->prepare('SELECT owner,letter_id,payload FROM postmark_pool_shares WHERE participant_id=? ORDER BY updated_at DESC,letter_id DESC');$s->execute([$identity]);
    $rows=[];foreach($s as $row)$rows[]=['owner'=>$row['owner'],'letter_id'=>(int)$row['letter_id']]+json_decode($row['payload'],true,32,JSON_THROW_ON_ERROR);
    json_response(['data'=>['verified'=>true,'user_id'=>'P-'.$identity,'rows'=>$rows]]);
}catch(PostmarkConflict $e){json_response(['error'=>$e->getMessage()],409);}
catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Pool account sync failed: '.get_class($e));json_response(['error'=>'合寄记录同步暂不可用，请稍后重试。'],503);}
