<?php
declare(strict_types=1);
require_once __DIR__.'/pooling.php';
function unit_state_effective(PDO $pdo,int $unitId,string $stage): void {
    $s=$pdo->prepare('SELECT status,event_date FROM postmark_unit_events WHERE unit_id=? AND stage=? AND deleted=0 ORDER BY id DESC LIMIT 1');$s->execute([$unitId,$stage]);$event=$s->fetch();
    $column=$stage==='origin'?'origin_status':'recipient_status';$date=$stage==='origin'?'received_date':'delivered_date';
    $pdo->prepare('UPDATE postmark_units SET '.$column.'=?,'.$date.'=? WHERE id=?')->execute([$event['status']??'pending',($event['status']??'')==='received'?$event['event_date']:null,$unitId]);
    if($stage==='recipient'){$s=$pdo->prepare('SELECT batch_id FROM postmark_dispatch_entries WHERE unit_id=?');$s->execute([$unitId]);$batch=$s->fetchColumn();if($batch){$s=$pdo->prepare("SELECT SUM(u.recipient_status<>'received') AS pending,MAX(u.delivered_date) AS last_date FROM postmark_units u JOIN postmark_dispatch_entries e ON e.unit_id=u.id WHERE e.batch_id=?");$s->execute([$batch]);$state=$s->fetch();$pdo->prepare('UPDATE postmark_dispatch_batches SET delivered_date=? WHERE id=?')->execute([(int)$state['pending']===0?$state['last_date']:null,$batch]);}}
}
function unit_state_add(PDO $pdo,int $unitId,string $stage,string $status,string $date,string $actor): void {
    if(!in_array($stage,['origin','recipient'],true)||!in_array($status,['received','lost','damaged','resend'],true))throw new InvalidArgumentException('状态无效。');
    $s=$pdo->prepare('SELECT status,event_date FROM postmark_unit_events WHERE unit_id=? AND stage=? AND deleted=0 ORDER BY id DESC LIMIT 1');$s->execute([$unitId,$stage]);$old=$s->fetch();
    if($old&&$old['status']===$status&&$old['event_date']===$date)return;
    $pdo->prepare('INSERT INTO postmark_unit_events(unit_id,stage,status,event_date,actor) VALUES(?,?,?,?,?)')->execute([$unitId,$stage,$status,$date,$actor]);$eventId=(int)$pdo->lastInsertId();
    $pdo->prepare('INSERT INTO postmark_unit_event_audit(event_id,actor,action,old_value,new_value) VALUES(?,?,?,?,?)')->execute([$eventId,$actor,'create','',json_encode(['status'=>$status,'date'=>$date],JSON_THROW_ON_ERROR)]);unit_state_effective($pdo,$unitId,$stage);
}
function unit_parent_received(PDO $pdo,int $id,string $date): void {
    $letter=pool_letter($pdo,$id,true);if(!$letter['sent_date']||$date<$letter['sent_date']||$date>date('Y-m-d'))throw new InvalidArgumentException('请先登记寄出，妥收日期不能早于寄出或晚于今天。');
    if(!$letter['returned_date'])$pdo->prepare('UPDATE postmark_letters SET returned_date=?,revision=revision+1 WHERE id=?')->execute([$date,$id]);
}
function unit_allocate_code(PDO $pdo,string $prefix): string {
    $pdo->prepare('INSERT IGNORE INTO postmark_unit_sequences(prefix,next_number) VALUES(?,1)')->execute([$prefix]);$s=$pdo->prepare('SELECT next_number FROM postmark_unit_sequences WHERE prefix=? FOR UPDATE');$s->execute([$prefix]);$s->fetchColumn();
    $s=$pdo->prepare("SELECT code FROM postmark_units WHERE LEFT(code,CHAR_LENGTH(?)+1)=CONCAT(?,'-')");$s->execute([$prefix,$prefix]);$used=[];foreach($s as $row){$suffix=substr($row['code'],strlen($prefix)+1);if(ctype_digit($suffix))$used[(int)$suffix]=true;}
    $next=1;while(isset($used[$next]))$next++;return $prefix.'-'.$next;
}
function unit_compact(PDO $pdo,int $id): void {
    $s=$pdo->prepare('SELECT codes_printed FROM postmark_pool_plans WHERE letter_id=?');$s->execute([$id]);if($s->fetchColumn())return;
    $s=$pdo->prepare('SELECT id,code FROM postmark_units WHERE letter_id=? ORDER BY id');$s->execute([$id]);$groups=[];foreach($s as $row){$prefix=substr($row['code'],0,strrpos($row['code'],'-'));$groups[$prefix][]=(int)$row['id'];}ksort($groups);
    foreach($groups as $prefix=>$ids){unit_allocate_code($pdo,$prefix);foreach($ids as $unitId)$pdo->prepare('UPDATE postmark_units SET code=? WHERE id=?')->execute(['temporary-'.bin2hex(random_bytes(16)),$unitId]);foreach($ids as $unitId)$pdo->prepare('UPDATE postmark_units SET code=? WHERE id=?')->execute([unit_allocate_code($pdo,$prefix),$unitId]);}
}
function unit_delete_unmailed(PDO $pdo,int $unitId,int $revision): array {
    $s=$pdo->prepare('SELECT * FROM postmark_units WHERE id=?');$s->execute([$unitId]);$unit=$s->fetch();if(!$unit)throw new InvalidArgumentException('实物编码不存在。');$id=(int)$unit['letter_id'];
    $pdo->beginTransaction();try{
        $letter=pool_letter($pdo,$id,true);if($letter['revision']!==$revision)throw new PostmarkConflict('记录已更新，请重新读取。');if($letter['sent_date'])throw new PostmarkConflict('寄出后不能删除实物编码，请使用状态登记或撤销。');
        $pdo->prepare('DELETE FROM postmark_units WHERE id=?')->execute([$unitId]);$pdo->prepare('UPDATE postmark_pool_items SET quantity=quantity-1 WHERE id=?')->execute([$unit['item_id']]);
        if($unit['member_id'])$pdo->prepare('UPDATE postmark_pool_allocations SET quantity=GREATEST(0,quantity-1) WHERE member_id=? AND item_id=?')->execute([$unit['member_id'],$unit['item_id']]);
        $pdo->prepare('DELETE FROM postmark_pool_items WHERE id=? AND quantity=0')->execute([$unit['item_id']]);unit_compact($pdo,$id);
        $pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$id]);pool_sync_shares($pdo,$id);$pdo->commit();return pool_read($pdo,$id);
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function pool_owner_connection(string $owner): PDO {
    if($owner===pool_owner())return db();$config=$GLOBALS['platform_root_config']['db'];
    if($owner!=='root'){$user=platform_user($owner);if(!$user||$user['status']!=='active'||$user['database_name']!=='postmark_u_'.$owner)throw new InvalidArgumentException('来源账号不可用。');$config['database']=$user['database_name'];}
    return new PDO(sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4',$config['host'],$config['port'],$config['database']),$config['username'],$config['password'],[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC,PDO::ATTR_EMULATE_PREPARES=>false]);
}
function unit_actor_context(array $input,callable $work) {
    $actor=pool_owner();$owner=$input['owner']??$actor;
    if(!is_string($owner)||($owner!=='root'&&!preg_match('/^[a-f0-9]{32}$/D',$owner)))throw new InvalidArgumentException('来源账号无效。');
    $identity=$actor!==$owner&&$actor!=='root'?pool_claim():null;
    if($actor!==$owner&&$actor!=='root'&&!$identity)throw new InvalidArgumentException('请先验证参与邮箱。');
    $pdo=pool_owner_connection($owner);$saved=$GLOBALS['platform_tenant']??null;$GLOBALS['platform_tenant']=$owner==='root'?null:['id'=>$owner];
    try{return $work($pdo,$actor,$owner,$identity);}finally{if($saved===null)unset($GLOBALS['platform_tenant']);else $GLOBALS['platform_tenant']=$saved;}
}
