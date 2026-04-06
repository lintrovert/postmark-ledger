<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_mode()||!postmark_permissions()['cards'])json_response(['error'=>'没有回收登记权限。'],403);
    $token=$_GET['token']??'';if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))throw new InvalidArgumentException('回收二维码无效。');
    $pdo=db();$method=$_SERVER['REQUEST_METHOD'];if(!in_array($method,['GET','POST'],true))json_response(['error'=>'不支持的请求方法。'],405);
    if($method==='POST')$pdo->beginTransaction();
    $s=$pdo->prepare("SELECT * FROM postmark_letters WHERE public_token=? AND record_kind='postmark'".($method==='POST'?' FOR UPDATE':''));$s->execute([$token]);$row=$s->fetch();if(!$row){if($pdo->inTransaction())$pdo->rollBack();json_response(['error'=>'本账号下没有这封求戳信。'],404);}
    if($method==='POST'&&!$row['returned_date']){
        $input=read_json();if(($input['revision']??null)!==(int)$row['revision'])throw new PostmarkConflict('资料已更新，请重新载入。');
        $date=postmark_date($input['returned_date']??'');if(!$date||!$row['sent_date']||$date<$row['sent_date']||$date>date('Y-m-d'))throw new InvalidArgumentException('请先登记寄出，并填写有效回收日期。');
        $check=$pdo->prepare('SELECT MAX(received_date) FROM postmark_units WHERE letter_id=?');$check->execute([$row['id']]);$lastReceived=$check->fetchColumn();if($lastReceived&&$date<$lastReceived)throw new InvalidArgumentException('整封回收日期不能早于已核收件的日期。');
        $pdo->prepare('UPDATE postmark_letters SET returned_date=?,revision=revision+1 WHERE id=?')->execute([$date,$row['id']]);$s->execute([$token]);$row=$s->fetch();
        pool_sync_shares($pdo,(int)$row['id']);
    }
    if($method==='POST'){$pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,inventory_closed) VALUES(?,1) ON DUPLICATE KEY UPDATE inventory_closed=1')->execute([$row['id']]);pool_sync_shares($pdo,(int)$row['id']);}
    if($pdo->inTransaction())$pdo->commit();json_response(['data'=>postmark_shape($row)]);
}catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();if($e instanceof PostmarkConflict)json_response(['error'=>$e->getMessage()],409);if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);json_response(['error'=>'回收登记暂不可用。'],503);}
