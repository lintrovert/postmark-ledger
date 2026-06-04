<?php
declare(strict_types=1);
require_once __DIR__.'/pooling.php';
function dispatch_from_sql(): string {
    return ' FROM postmark_units u JOIN postmark_pool_members m ON m.id=u.member_id JOIN postmark_pool_items i ON i.id=u.item_id JOIN postmark_letters l ON l.id=u.letter_id LEFT JOIN postmark_pool_plans p ON p.letter_id=l.id LEFT JOIN postmark_dispatch_entries e ON e.unit_id=u.id LEFT JOIN postmark_dispatch_batches b ON b.id=e.batch_id';
}
function dispatch_state_sql(): string {
    return "CASE WHEN i.mailing_mode='direct' THEN 'direct' WHEN b.status='sent' THEN 'sent' WHEN b.id IS NOT NULL THEN 'batched' WHEN u.origin_status='received' THEN 'ready' WHEN u.origin_status='pending' THEN IF(p.inventory_closed=1,'missing','waiting') ELSE u.origin_status END";
}
// The suffix is built only by internal callers; all request values are bound parameters.
function dispatch_rows(PDO $pdo,string $suffix=' ORDER BY m.email,u.id',array $params=[]): array {
    $s=$pdo->prepare('SELECT u.id,u.code,u.public_token,u.received_date,u.origin_status,u.recipient_status,u.letter_id,m.participant_id,m.email,m.display_name,m.return_address,l.letter_no,l.returned_date,l.revision AS letter_revision,i.name,i.stamp_name,i.stamp_number,i.mailing_mode,p.expected_send_date,p.inventory_closed,b.id AS batch_id,b.batch_no,b.public_token AS batch_token,b.status AS batch_status,b.sent_date AS dispatch_date,b.revision AS batch_revision,b.tracking_number,b.return_address AS batch_address,'.dispatch_state_sql().' AS state'.dispatch_from_sql().$suffix);
    $s->execute($params);$rows=$s->fetchAll();
    foreach($rows as &$row){
        foreach(['id','letter_id','letter_revision'] as $key)$row[$key]=(int)$row[$key];
        $row['batch_id']=$row['batch_id']===null?null:(int)$row['batch_id'];$row['batch_revision']=$row['batch_revision']===null?null:(int)$row['batch_revision'];
        $row['user_id']='P-'.$row['participant_id'];$row['quantity']=1;
        $row['owner']=pool_owner();
        $row['can_batch']=$row['state']==='ready'&&$row['mailing_mode']==='enclosed';
    }unset($row);return $rows;
}
function dispatch_member_ids(PDO $pdo,int $id): array {
    $s=$pdo->prepare('SELECT m.letter_id,m.id,m.received_date FROM postmark_units m JOIN postmark_dispatch_entries e ON e.unit_id=m.id WHERE e.batch_id=? ORDER BY m.letter_id,m.id');$s->execute([$id]);return $s->fetchAll();
}
function dispatch_insert_batch(PDO $pdo,array $rows,string $address): array {
    $no='RT-'.date('Ymd').'-'.strtoupper(bin2hex(random_bytes(4)));
    $first=$rows[0];
    $pdo->prepare('INSERT INTO postmark_dispatch_batches(batch_no,participant_id,display_name,email,return_address,public_token) VALUES(?,?,?,?,?,?)')
        ->execute([$no,$first['participant_id'],$first['display_name'],$first['email'],$address,bin2hex(random_bytes(16))]);
    $id=(int)$pdo->lastInsertId();
    $entry=$pdo->prepare('INSERT INTO postmark_dispatch_entries(unit_id,batch_id) VALUES(?,?)');
    foreach($rows as $row)$entry->execute([$row['id'],$id]);
    return ['id'=>$id,'batch_no'=>$no];
}
function dispatch_touch_sources(PDO $pdo,array $rows): void {
    $update=$pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?');
    foreach(array_unique(array_column($rows,'letter_id')) as $id){$update->execute([$id]);pool_sync_shares($pdo,(int)$id);}
}
function dispatch_packable_units(PDO $pdo,string $participant): array {
    $s=$pdo->prepare('SELECT u.id,u.letter_id,l.revision AS letter_revision,m.participant_id,m.display_name,m.email,m.return_address'.
        dispatch_from_sql()." WHERE m.participant_id=? AND ".dispatch_state_sql()."='ready' ORDER BY u.letter_id,u.id");
    $s->execute([$participant]);return $s->fetchAll();
}
function dispatch_pack_plan(array $rows): array {
    return ['total'=>count($rows),'batches'=>(int)ceil(count($rows)/100),'addresses'=>array_values(array_unique(array_column($rows,'return_address'))),
        'digest'=>hash('sha256',json_encode($rows,JSON_THROW_ON_ERROR))];
}
function dispatch_pack_all(PDO $pdo,array $input): array {
    $participant=$input['participant']??'';
    if(!is_string($participant)||!preg_match('/^[a-f0-9]{32}$/D',$participant))throw new InvalidArgumentException('参与人编号无效。');
    $address=pool_text($input['return_address']??null,2000,'本批回信地址');
    $digest=$input['digest']??null;
    if(!is_string($digest)||!preg_match('/^[a-f0-9]{64}$/D',$digest))throw new InvalidArgumentException('请重新核对待寄件。');
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL READ COMMITTED');
    $pdo->beginTransaction();
    try{
        $first=dispatch_packable_units($pdo,$participant);
        if(!$first || dispatch_pack_plan($first)['digest']!==$digest)throw new PostmarkConflict('待寄件已变更，请刷新后核对。');
        foreach(array_unique(array_column($first,'letter_id')) as $id)pool_letter($pdo,(int)$id,true);
        $rows=dispatch_packable_units($pdo,$participant);
        if(dispatch_pack_plan($rows)['digest']!==$digest)throw new PostmarkConflict('待寄件已变更，请刷新后核对。');
        $batches=[];
        foreach(array_chunk($rows,100) as $parts)$batches[]=dispatch_insert_batch($pdo,$parts,$address);
        dispatch_touch_sources($pdo,$rows);
        $pdo->commit();return ['count'=>count($rows),'batch_count'=>count($batches)];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function dispatch_create(PDO $pdo,array $input): array {
    $selected=$input['units']??null;
    if(!is_array($selected)||!array_is_list($selected)||!$selected||count($selected)>100)throw new InvalidArgumentException('请选择同一用户的 1–100 条待寄明细。');
    $ids=[];foreach($selected as $entry){if(!is_array($entry)||!is_int($entry['id']??null)||$entry['id']<1||!is_int($entry['revision']??null)||isset($ids[$entry['id']]))throw new InvalidArgumentException('明细编号或版本无效。');$ids[$entry['id']]=$entry['revision'];}
    $address=pool_text($input['return_address']??null,2000,'本批回信地址');
    $pdo->beginTransaction();try{
        $s=$pdo->prepare('SELECT id,letter_id FROM postmark_units WHERE id IN ('.implode(',',array_fill(0,count($ids),'?')).') ORDER BY letter_id,id');$s->execute(array_keys($ids));$members=$s->fetchAll();
        if(count($members)!==count($ids))throw new PostmarkConflict('明细已变化，请刷新后重新选择。');
        foreach(array_unique(array_column($members,'letter_id')) as $letterId)pool_letter($pdo,(int)$letterId,true);
        $rows=dispatch_rows($pdo,' WHERE u.id IN ('.implode(',',array_fill(0,count($ids),'?')).') ORDER BY u.letter_id,u.id',array_keys($ids));
        if(count($rows)!==count($ids))throw new PostmarkConflict('明细已变化，请刷新。');
        $participant=$rows[0]['participant_id'];
        foreach($rows as $row){
            if($row['participant_id']!==$participant)throw new InvalidArgumentException('只能把同一用户的物品合并寄出。');
            if($row['letter_revision']!==$ids[$row['id']])throw new PostmarkConflict('来源信件已更新，请刷新核对后再安排。');
            if(!$row['can_batch'])throw new PostmarkConflict('只能安排已回收、实收充足且未进入其他批次的物品。');
        }
        $batch=dispatch_insert_batch($pdo,$rows,$address);
        dispatch_touch_sources($pdo,$rows);
        $pdo->commit();return $batch;
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function dispatch_update(PDO $pdo,int $id,array $input): void {
    $pdo->beginTransaction();try{
        // Lock sources in the same order as creation and record edits.
        $members=dispatch_member_ids($pdo,$id);if(!$members)throw new InvalidArgumentException('寄回批次不存在。');
        foreach(array_unique(array_column($members,'letter_id')) as $letterId)pool_letter($pdo,(int)$letterId,true);
        $s=$pdo->prepare('SELECT * FROM postmark_dispatch_batches WHERE id=? FOR UPDATE');$s->execute([$id]);$batch=$s->fetch();
        if(!$batch||($input['revision']??null)!==(int)$batch['revision'])throw new PostmarkConflict('批次已更新，请刷新后重试。');
        if($batch['status']!=='draft')throw new PostmarkConflict('已寄出批次不能重复登记或取消。');
        if(($input['action']??'')==='cancel')$pdo->prepare('DELETE FROM postmark_dispatch_batches WHERE id=?')->execute([$id]);
        elseif(($input['action']??'')==='send'){
            $date=postmark_date($input['sent_date']??null);if(!$date||$date>date('Y-m-d'))throw new InvalidArgumentException('请填写不晚于今天的实际寄出日期。');
            foreach($members as $member){$letter=pool_letter($pdo,(int)$member['letter_id']);if(!$member['received_date']||$date<$member['received_date'])throw new InvalidArgumentException('寄回日期不能早于所选实物的核收日期。');}
            $s=$pdo->prepare("SELECT COUNT(*) FROM postmark_units u JOIN postmark_dispatch_entries e ON e.unit_id=u.id WHERE e.batch_id=? AND u.origin_status<>'received'");$s->execute([$id]);if($s->fetchColumn())throw new PostmarkConflict('批次内有状态已变为遗失、损坏或补寄的件，请取消批次重新核对。');
            $tracking=pool_text($input['tracking_number']??'',128,'单号',false);
            require_once __DIR__.'/tracking-carriers.php';
            $carrier=$input['carrier']??'china-post';
            if (!is_string($carrier) || !isset(tracking_carriers()[$carrier]) || ($carrier!=='china-post' && $tracking==='')) throw new InvalidArgumentException('请核对寄回物流公司和单号。');
            $pdo->prepare("UPDATE postmark_dispatch_batches SET status='sent',sent_date=?,tracking_number=?,carrier=?,revision=revision+1 WHERE id=?")->execute([$date,$tracking,$carrier,$id]);
        }else throw new InvalidArgumentException('批次操作无效。');
        foreach(array_unique(array_column($members,'letter_id')) as $letterId){$pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$letterId]);pool_sync_shares($pdo,(int)$letterId);}
        $pdo->commit();
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
