<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/pooling.php';require_once __DIR__.'/../lib/participant-query.php';
handle_cors();header('Cache-Control: no-store');require_admin();
if(!in_array($_SERVER['REQUEST_METHOD'],['GET','PUT'],true))json_response(['error'=>'仅支持 GET 或 PUT。'],405);
try{
    $identity=pool_claim();
    $view=participant_query_text($_GET,'view',20)?:'list';if(!in_array($view,['list','detail','batches','batch_detail'],true))throw new InvalidArgumentException('参与记录视图无效。');
    if($identity===null){if($_SERVER['REQUEST_METHOD']==='PUT'||$view!=='list')json_response(['error'=>'请先验证账号邮箱。'],403);json_response(['data'=>['verified'=>false,'rows'=>[],'page'=>1,'pages'=>1,'total'=>0,'unit_total'=>0]]);}
    $base=['verified'=>true,'user_id'=>'P-'.$identity];$pdo=platform_db();
    if($_SERVER['REQUEST_METHOD']==='PUT'){
        $unitPage=participant_unit_page($_GET);
        require_once __DIR__.'/../lib/participant-edit.php';$input=read_json();participant_update($identity,$input);
        json_response(['data'=>$base+['rows'=>[participant_detail($pdo,$identity,$input['owner'],$input['letter_id'],$unitPage)]]]);
    }
    if($view==='detail'){
        $owner=participant_query_text($_GET,'owner',32);$raw=participant_query_text($_GET,'letter_id',20);$id=filter_var($raw,FILTER_VALIDATE_INT);
        if(!$id||$id<1)throw new InvalidArgumentException('参与记录编号无效。');
        json_response(['data'=>$base+['rows'=>[participant_detail($pdo,$identity,$owner,$id,participant_unit_page($_GET))]]]);
    }
    if($view==='batches'||$view==='batch_detail'){
        require_once __DIR__.'/../lib/participant-batches.php';
        $data=$view==='batches'?participant_batches($pdo,$identity,$_GET):participant_batch_units($pdo,$identity,$_GET);
        json_response(['data'=>$base+$data]);
    }
    json_response(['data'=>$base+participant_page($pdo,$identity,$_GET)]);
}catch(PostmarkConflict $e){json_response(['error'=>$e->getMessage()],409);}
catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Pool account sync failed: '.get_class($e));json_response(['error'=>'合寄记录同步暂不可用，请稍后重试。'],503);}
