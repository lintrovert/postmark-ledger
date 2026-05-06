<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/unit-state.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if($_SERVER['REQUEST_METHOD']!=='POST')json_response(['error'=>'请使用参与人签收工具。'],405);
    $input=read_json();if(($input['confirmed']??false)!==true)throw new InvalidArgumentException('请明确确认实物已收到。');
    $identity=pool_claim();if(!$identity)json_response(['error'=>'请先验证参与邮箱。'],403);
    $result=unit_actor_context($input,function(PDO $pdo,string $actor,string $owner)use($input,$identity){
        $token=$input['token']??'';if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))throw new InvalidArgumentException('二维码无效。');$batch=($input['batch']??false)===true;
        if($batch){
            $s=$pdo->prepare("SELECT id,batch_no FROM postmark_dispatch_batches WHERE public_token=? AND participant_id=? AND status='sent'");
            $s->execute([$token,$identity]);$parcel=$s->fetch();
            if(!$parcel)throw new InvalidArgumentException('此总包不属于您或尚未寄出。');
            if(array_key_exists('expected_batch_no',$input) && $input['expected_batch_no']!==$parcel['batch_no'])throw new InvalidArgumentException('总包不匹配，请扫描所选批次的二维码。');
            $batchId=(int)$parcel['id'];
            $s=$pdo->prepare('SELECT u.id,u.letter_id FROM postmark_units u JOIN postmark_dispatch_entries e ON e.unit_id=u.id WHERE e.batch_id=? ORDER BY u.letter_id,u.id');$s->execute([$batchId]);
        }
        else{$s=$pdo->prepare('SELECT u.id,u.letter_id FROM postmark_units u JOIN postmark_pool_members m ON m.id=u.member_id WHERE u.public_token=? AND m.participant_id=?');$s->execute([$token,$identity]);}
        $units=$s->fetchAll();if(!$units)throw new InvalidArgumentException('此件不属于您。');$pdo->beginTransaction();try{
            foreach(array_unique(array_column($units,'letter_id')) as $letterId)pool_letter($pdo,(int)$letterId,true);
            $changed=[];$count=0;
            foreach($units as $unit){$s=$pdo->prepare('SELECT u.recipient_status,i.mailing_mode,l.sent_date,b.status AS batch_status,b.sent_date AS return_sent FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id JOIN postmark_letters l ON l.id=u.letter_id LEFT JOIN postmark_dispatch_entries e ON e.unit_id=u.id LEFT JOIN postmark_dispatch_batches b ON b.id=e.batch_id WHERE u.id=?');$s->execute([$unit['id']]);$row=$s->fetch();if($row['mailing_mode']==='direct'?!$row['sent_date']:$row['batch_status']!=='sent')throw new InvalidArgumentException('此件尚未寄给您。');if($row['recipient_status']!=='received'){unit_state_add($pdo,(int)$unit['id'],'recipient','received',date('Y-m-d'),$actor);$changed[]=$unit['letter_id'];$count++;}}
            if($batch)$pdo->prepare('UPDATE postmark_dispatch_batches SET delivered_date=COALESCE(delivered_date,?) WHERE id=?')->execute([date('Y-m-d'),$batchId]);
            foreach(array_unique($changed) as $letterId){$pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$letterId]);pool_sync_shares($pdo,(int)$letterId);}$pdo->commit();return ['received'=>$count,'message'=>$count?'已签收 '.$count.' 件。':'已签收，无新增登记。'];
        }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
    });json_response(['data'=>$result]);
}catch(PostmarkConflict $e){json_response(['error'=>$e->getMessage()],409);}
catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Participant receipt failed: '.get_class($e));json_response(['error'=>'签收暂不可用，请刷新核对。'],503);}
