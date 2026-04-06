<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/unit-state.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    $method=$_SERVER['REQUEST_METHOD'];if(!in_array($method,['GET','POST','PUT','DELETE'],true))json_response(['error'=>'不支持的请求方法。'],405);
    $input=$method==='GET'?$_GET:read_json();$id=filter_var($input['unit_id']??null,FILTER_VALIDATE_INT);if(!$id||$id<1)throw new InvalidArgumentException('请选择实物编码。');
    if(($input['owner']??pool_owner())===pool_owner()&&!postmark_permissions()['cards'])json_response(['error'=>'没有逐件状态管理权限。'],403);
    $result=unit_actor_context($input,function(PDO $pdo,string $actor,string $owner,?string $identity)use($method,$input,$id){
        $s=$pdo->prepare('SELECT u.*,i.mailing_mode,m.participant_id,b.status AS dispatch_status,b.sent_date AS dispatch_date FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id LEFT JOIN postmark_pool_members m ON m.id=u.member_id LEFT JOIN postmark_dispatch_entries e ON e.unit_id=u.id LEFT JOIN postmark_dispatch_batches b ON b.id=e.batch_id WHERE u.id=?');$s->execute([$id]);$unit=$s->fetch();
        if(!$unit||($actor!==$owner&&$actor!=='root'&&$identity!==$unit['participant_id']))throw new InvalidArgumentException('无权读取此件状态。');
        if($method==='GET'){$s=$pdo->prepare('SELECT * FROM postmark_unit_events WHERE unit_id=? ORDER BY id DESC');$s->execute([$id]);$events=$s->fetchAll();foreach($events as &$event){$event['id']=(int)$event['id'];$event['can_edit']=$actor==='root'||$event['actor']===$actor;}$s=$pdo->prepare('SELECT a.* FROM postmark_unit_event_audit a JOIN postmark_unit_events e ON e.id=a.event_id WHERE e.unit_id=? ORDER BY a.id DESC');$s->execute([$id]);return ['events'=>$events,'audit'=>$s->fetchAll()];}
        $pdo->beginTransaction();try{
            $letter=pool_letter($pdo,(int)$unit['letter_id'],true);
            if($method==='POST'){
                $stage=$input['stage']??'origin';if($stage==='origin'&&$actor!==$owner&&$actor!=='root')throw new InvalidArgumentException('参与人不能更改原总包核收状态。');
                $status=$input['status']??'';$date=postmark_date($input['event_date']??date('Y-m-d'));if(!$date||$date>date('Y-m-d'))throw new InvalidArgumentException('状态日期无效。');
                if($stage==='origin'){if($unit['mailing_mode']==='direct')throw new InvalidArgumentException('实寄件跳过原总包核收。');unit_parent_received($pdo,(int)$unit['letter_id'],$date);}
                else{if($unit['mailing_mode']==='direct')$sent=$letter['sent_date'];else $sent=$unit['dispatch_status']==='sent'?$unit['dispatch_date']:null;if(!$sent||$date<$sent)throw new InvalidArgumentException('此件尚未寄给参与人，或状态日期早于寄出。');}
                unit_state_add($pdo,$id,$stage,$status,$date,$actor);
            }else{
                $eventId=$input['event_id']??null;if(!is_int($eventId))throw new InvalidArgumentException('状态登记编号无效。');$s=$pdo->prepare('SELECT * FROM postmark_unit_events WHERE id=? AND unit_id=? FOR UPDATE');$s->execute([$eventId,$id]);$event=$s->fetch();
                if(!$event||($actor!=='root'&&$event['actor']!==$actor))throw new InvalidArgumentException('仅状态登记人或系统管理员可修改和撤销。');
                $new=$event;
                if($method==='DELETE')$new['deleted']=1;
                else{$new['status']=$input['status']??'';if(!in_array($new['status'],['received','lost','damaged','resend'],true))throw new InvalidArgumentException('状态无效。');$new['event_date']=postmark_date($input['event_date']??$event['event_date']);if(!$new['event_date']||$new['event_date']>date('Y-m-d'))throw new InvalidArgumentException('状态日期无效。');$new['deleted']=0;}
                $pdo->prepare('UPDATE postmark_unit_events SET status=?,event_date=?,deleted=? WHERE id=?')->execute([$new['status'],$new['event_date'],$new['deleted'],$eventId]);
                $pdo->prepare('INSERT INTO postmark_unit_event_audit(event_id,actor,action,old_value,new_value) VALUES(?,?,?,?,?)')->execute([$eventId,$actor,$method==='DELETE'?'revoke':'edit',json_encode($event,JSON_THROW_ON_ERROR),json_encode($new,JSON_THROW_ON_ERROR)]);unit_state_effective($pdo,$id,$event['stage']);
            }
            $pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$unit['letter_id']]);pool_sync_shares($pdo,(int)$unit['letter_id']);$pdo->commit();return ['updated'=>true];
        }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
    });json_response(['data'=>$result]);
}catch(PostmarkConflict $e){json_response(['error'=>$e->getMessage()],409);}
catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Unit event failed: '.get_class($e));json_response(['error'=>'状态操作暂不可用。'],503);}
