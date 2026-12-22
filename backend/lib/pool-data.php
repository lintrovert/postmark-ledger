<?php
declare(strict_types=1);
function pool_owner(): string {return $GLOBALS['platform_tenant']['id']??'root';}
function pool_root_table(string $table): string {
    if(!in_array($table,['postmark_pool_identities','postmark_pool_shares'],true))throw new LogicException('Invalid shared table');
    $name=$GLOBALS['platform_root_config']['db']['database'];
    if(!is_string($name)||!preg_match('/^[a-zA-Z0-9_]+$/D',$name))throw new RuntimeException('Invalid root schema');
    return '`'.$name.'`.`'.$table.'`';
}
function pool_email($email): string {
    if(!is_string($email)||strlen($email)>254)throw new InvalidArgumentException('请填写有效的参与人邮箱。');
    $email=strtolower(trim($email));if(!filter_var($email,FILTER_VALIDATE_EMAIL))throw new InvalidArgumentException('请填写有效的参与人邮箱。');return $email;
}
function pool_text($value,int $max,string $label,bool $required=true): string {
    if(!is_string($value)||mb_strlen($value)>$max||str_contains($value,"\0")||($required&&trim($value)===''))throw new InvalidArgumentException($label.'不能为空或超过长度限制。');return trim($value);
}
function pool_quantity($value,bool $zero=false): int {
    if(!is_int($value)||$value<($zero?0:1)||$value>1000)throw new InvalidArgumentException('数量须为'.($zero?'0':'1').'–1000 的整数。');return $value;
}
function pool_segment($value,string $label,bool $required=true): string {
    $value=pool_text($value,32,$label,$required);if(preg_match('/[\s\-\/\\\\?#&<>]/u',$value))throw new InvalidArgumentException($label.'不能包含空白、连字符或 URL 分隔符。');return $value;
}
function pool_letter(PDO $pdo,int $id,bool $lock=false): array {
    $letter=postmark_get($pdo,$id,$lock);if($letter['record_kind']!=='postmark')throw new InvalidArgumentException('此功能仅适用于求戳信。');return $letter;
}
function pool_read(PDO $pdo,int $id): array {
    $letter=pool_letter($pdo,$id);
    $s=$pdo->prepare('SELECT * FROM postmark_pool_items WHERE letter_id=? ORDER BY id');$s->execute([$id]);$items=$s->fetchAll();
    $s=$pdo->prepare("SELECT m.*,n.status AS notice_status,n.last_error,n.sent_at,n.attempts,(n.status='sending' AND n.attempted_at<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 5 MINUTE)) AS stale FROM postmark_pool_members m LEFT JOIN postmark_pool_notices n ON n.member_id=m.id WHERE m.letter_id=? ORDER BY m.id");$s->execute([$id]);$members=$s->fetchAll();
    $s=$pdo->prepare('SELECT u.*,i.mailing_mode,i.name AS carrier,b.batch_no,b.status AS dispatch_status,b.sent_date AS dispatch_date,b.tracking_number FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id LEFT JOIN postmark_dispatch_entries e ON e.unit_id=u.id LEFT JOIN postmark_dispatch_batches b ON b.id=e.batch_id WHERE u.letter_id=? ORDER BY u.id');$s->execute([$id]);$units=$s->fetchAll();
    $received=0;$managed=0;$hasBatch=false;$hasNotices=false;
    foreach($units as &$unit){foreach(['id','letter_id','item_id'] as $key)$unit[$key]=(int)$unit[$key];$unit['member_id']=$unit['member_id']===null?null:(int)$unit['member_id'];$unit['state']=$unit['recipient_status']!=='pending'?($unit['recipient_status']==='received'?'delivered':$unit['recipient_status']):($unit['dispatch_status']==='sent'?'sent':($unit['batch_no']?'batched':($unit['origin_status']==='pending'?'waiting':$unit['origin_status'])));if($unit['mailing_mode']==='direct'&&$unit['state']==='waiting')$unit['state']='direct';if($unit['mailing_mode']!=='direct'){$managed++;if($unit['origin_status']==='received')$received++;}if($unit['batch_no'])$hasBatch=true;}unset($unit);
    foreach($members as &$member){$member['id']=(int)$member['id'];$member['user_id']='P-'.$member['participant_id'];$member['allocations']=[];$member['stale']=(bool)$member['stale'];if($member['notice_status'])$hasNotices=true;
        foreach($items as $item){$count=0;foreach($units as $unit)if($unit['member_id']===$member['id']&&$unit['item_id']===(int)$item['id'])$count++;if($count)$member['allocations'][]=['item_id'=>(int)$item['id'],'quantity'=>$count];}
    }unset($member);
    foreach($items as &$item){$item['id']=(int)$item['id'];$item['quantity']=(int)$item['quantity'];$item['received_quantity']=0;$item['allocated']=0;foreach($units as $unit)if($unit['item_id']===$item['id']){$item['received_quantity']+=(int)(bool)$unit['received_date'];$item['allocated']+=(int)($unit['member_id']!==null);}$item['retained']=$item['quantity']-$item['allocated'];}unset($item);
    $s=$pdo->prepare('SELECT * FROM postmark_pool_plans WHERE letter_id=?');$s->execute([$id]);$plan=$s->fetch()?:['expected_send_date'=>null,'code_date'=>$letter['postmark_date']?:substr($letter['created_at'],0,10),'stamp_type'=>'纪念','contact_enabled'=>false,'contact_wechat'=>'','contact_phone'=>'','contact_address'=>''];$plan['contact_enabled']=(bool)$plan['contact_enabled'];$plan['code_date']=$plan['code_date']?:($letter['postmark_date']?:substr($letter['created_at'],0,10));$plan['inventory_closed']=(bool)($plan['inventory_closed']??false);$plan['codes_printed']=(bool)($plan['codes_printed']??false);foreach($units as &$u)if($plan['inventory_closed']&&$u['state']==='waiting')$u['state']='missing';unset($u);
    $s=$pdo->prepare('SELECT m.message,m.created_at,u.code FROM postmark_unit_messages m LEFT JOIN postmark_units u ON u.id=m.unit_id WHERE m.letter_id=? ORDER BY m.id DESC LIMIT 100');$s->execute([$id]);
    return ['letter'=>$letter,'items'=>$items,'members'=>$members,'units'=>$units,'messages'=>$s->fetchAll(),'member_count'=>count($members),'plan'=>$plan,'expected_send_date'=>$plan['expected_send_date'],'locked'=>$hasNotices||$hasBatch||$received>0||!!$letter['sent_date'],'notice_locked'=>$hasNotices,'missing_count'=>count(array_filter($units,fn($u)=>$u['mailing_mode']!=='direct'&&in_array($u['state'],['missing','lost'],true))),'managed_count'=>$managed,'direct_count'=>count($units)-$managed,'waiting_count'=>$managed-$received,'mail_enabled'=>postmark_permissions()['notifications']&&!empty(app_config()['mail']['enabled'])&&postmark_mail_settings($pdo)['enabled']];
}
function pool_forget_shares(PDO $pdo,int $id): void {$pdo->prepare('DELETE FROM '.pool_root_table('postmark_pool_shares').' WHERE owner=? AND letter_id=?')->execute([pool_owner(),$id]);}
function pool_sync_shares(PDO $pdo,int $id): void {
    $data=pool_read($pdo,$id);pool_forget_shares($pdo,$id);
    $insert=$pdo->prepare('INSERT INTO '.pool_root_table('postmark_pool_shares').'(owner,letter_id,participant_id,payload) VALUES(?,?,?,?)');
    foreach($data['members'] as $member){
        $units=[];$sent=false;
        foreach($data['units'] as $unit)if($unit['member_id']===$member['id']){foreach($data['items'] as $item)if($item['id']===$unit['item_id'])$name=($item['stamp_name']?:$data['letter']['requested_postmark']).' / '.$item['name'];$units[]=['unit_id'=>$unit['id'],'code'=>$unit['code'],'item_id'=>$unit['item_id'],'name'=>$name,'state'=>$unit['state'],'received_date'=>$unit['received_date'],'batch_no'=>$unit['batch_no'],'dispatch_date'=>$unit['dispatch_date'],'tracking_number'=>$unit['tracking_number'],'mailing_mode'=>$unit['mailing_mode'],'recipient_status'=>$unit['recipient_status']];$sent=$sent||$unit['dispatch_status']==='sent'||($unit['mailing_mode']==='direct'&&!!$data['letter']['sent_date']);}
        // Explicit whitelist: no tokens, other participants, organizer notes or private contact settings.
        $payload=['letter_no'=>$data['letter']['letter_no'],'requested_postmark'=>$data['letter']['requested_postmark'],'sent_date'=>$data['letter']['sent_date'],'returned_date'=>$data['letter']['returned_date'],'expected_send_date'=>$data['expected_send_date'],'display_name'=>$member['display_name'],'email'=>$member['email'],'return_address'=>$member['return_address'],'units'=>$units,'notice_status'=>$member['notice_status'],'revision'=>$data['letter']['revision'],'can_edit_address'=>!$sent,'can_edit_quantity'=>!$sent&&!$data['letter']['sent_date']&&!$data['locked']];
        $payload['items']=array_map(function($item)use($units){return ['item_id'=>$item['id'],'name'=>$item['stamp_name'].' / '.$item['name'],'quantity'=>count(array_filter($units,fn($unit)=>$unit['item_id']===$item['id']))];},$data['items']);
        $insert->execute([pool_owner(),$id,$member['participant_id'],json_encode($payload,JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR)]);
    }
}
function pool_save(PDO $pdo,int $id,array $input): array {
    $pdo->beginTransaction();try{
        pool_write($pdo,$id,$input);
        $pdo->commit();return pool_read($pdo,$id);
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}

// 建单时信件和逐件分配共用同一事务，任一步失败都不留下半张单。
function pool_write(PDO $pdo,int $id,array $input): void {
        if(!$pdo->inTransaction())throw new LogicException('明细写入需要事务。');
        $letter=pool_letter($pdo,$id,true);$old=pool_read($pdo,$id);
        if(($input['revision']??null)!==$letter['revision'])throw new PostmarkConflict('资料已更新，请重新读取后再保存。');
        $plan=$input['plan']??[];if(!is_array($plan))throw new InvalidArgumentException('编码与公开设置格式无效。');
        $date=postmark_date($plan['expected_send_date']??null);if($date&&$letter['returned_date']&&$date<$letter['returned_date'])throw new InvalidArgumentException('预计寄回日期不能早于回收日期。');
        if($old['notice_locked']&&$date!==$old['expected_send_date'])throw new PostmarkConflict('已安排回收通知，预计日期已锁定。');
        $codeDate=postmark_date($plan['code_date']??$old['plan']['code_date']);if(!$codeDate)throw new InvalidArgumentException('请填写编码日期。');
        $type=pool_segment($plan['stamp_type']??'纪念','邮戳类型');
        if($old['units']&&($codeDate!==$old['plan']['code_date']||$type!==$old['plan']['stamp_type']))throw new PostmarkConflict('已生成逐件编码，编码日期和邮戳类型不可更改。');
        if(!is_bool($plan['contact_enabled']??false))throw new InvalidArgumentException('联系方式开关无效。');
        $wechat=pool_text($plan['contact_wechat']??'',128,'微信号',false);$phone=pool_text($plan['contact_phone']??'',64,'手机号',false);$contact=pool_text($plan['contact_address']??'',2000,'联系地址',false);
        if(!$old['locked']){pool_save_contents($pdo,$id,$input,$old,$codeDate,$type);unit_compact($pdo,$id);}
        elseif(array_key_exists('items',$input)||array_key_exists('members',$input))throw new PostmarkConflict('已寄出或开始核收，种类、数量和归属不能修改。');
        $pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,expected_send_date,code_date,stamp_type,contact_enabled,contact_wechat,contact_phone,contact_address) VALUES(?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE expected_send_date=VALUES(expected_send_date),code_date=VALUES(code_date),stamp_type=VALUES(stamp_type),contact_enabled=VALUES(contact_enabled),contact_wechat=VALUES(contact_wechat),contact_phone=VALUES(contact_phone),contact_address=VALUES(contact_address)')->execute([$id,$date,$codeDate,$type,(int)($plan['contact_enabled']??false),$wechat,$phone,$contact]);
        $pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$id]);pool_sync_shares($pdo,$id);
}
function pool_save_contents(PDO $pdo,int $id,array $input,array $old,string $codeDate,string $type): void {
    $items=$input['items']??[];$members=$input['members']??[];
    if(!is_array($items)||!array_is_list($items)||count($items)>50||!is_array($members)||!array_is_list($members)||count($members)>100)throw new InvalidArgumentException('每封信最多 50 种载体明细、100 位参与人。');
    $clean=[];$keys=[];$oldItems=array_column($old['items'],null,'id');$total=0;$stampNames=[];
    foreach($items as $item){
        if(!is_array($item))throw new InvalidArgumentException('载体明细无效。');
        $name=pool_segment($item['name']??null,'载体类型');$stamp=pool_text($item['stamp_name']??$old['letter']['requested_postmark'],160,'戳名');$number=pool_segment($item['stamp_number']??'','戳号',false);$mode=$item['mailing_mode']??'enclosed';if(!in_array($mode,['enclosed','direct'],true)||($mode==='direct'&&!preg_match('/明信片|信封/u',$name)))throw new InvalidArgumentException('只有明信片或信封载体可设为实寄。');$quantity=pool_quantity($item['quantity']??null);$total+=$quantity;
        $key=$stamp.'|'.$number.'|'.$name.'|'.$mode;if(isset($keys[$key]))throw new InvalidArgumentException('同一邮戳和载体不能重复添加。');$keys[$key]=true;$stampNames[$stamp]=$number;
        $itemId=$item['id']??0;if(!is_int($itemId)||($itemId&&!isset($oldItems[$itemId])))throw new InvalidArgumentException('载体编号无效。');
        if($itemId){$previous=$oldItems[$itemId];if($quantity<(int)$previous['quantity'] && !postmark_permissions()['remove_records'])throw new InvalidArgumentException('没有删除逐件记录的权限。');if($previous['name']!==$name||$previous['stamp_name']!==$stamp||$previous['stamp_number']!==$number||$previous['mailing_mode']!==$mode)throw new PostmarkConflict('已生成的编码字段不可改名；请删除未寄出的该行后重新添加。');unset($oldItems[$itemId]);}
        $clean[]=['id'=>$itemId,'name'=>$name,'stamp_name'=>$stamp,'stamp_number'=>$number,'mailing_mode'=>$mode,'quantity'=>$quantity];
    }
    if($total>1000)throw new InvalidArgumentException('每封求戳信最多 1000 件。');
    if(count($stampNames)>1&&(in_array('',$stampNames,true)||count(array_unique($stampNames))!==count($stampNames)))throw new InvalidArgumentException('有多个邮戳时，请为每个戳名填写不同的戳号。');
    $existingLanguages=array_column($old['members'],'mail_language','email');
    $cleanMembers=[];$emails=[];$totals=array_fill(0,count($clean),0);
    foreach($members as $member){
        if(!is_array($member))throw new InvalidArgumentException('参与人格式无效。');$email=pool_email($member['email']??null);if(isset($emails[$email]))throw new InvalidArgumentException('同一封信不能重复添加同一邮箱。');$emails[$email]=true;
        $name=pool_text($member['display_name']??null,128,'参与人姓名');$address=pool_text($member['return_address']??null,2000,'回信地址');$allocation=$member['quantities']??null;
        if(!is_array($allocation)||!array_is_list($allocation)||count($allocation)!==count($clean))throw new InvalidArgumentException('分配数量与载体明细不一致。');
        foreach($allocation as $i=>$q)$totals[$i]+=pool_quantity($q,true);
        if(!array_sum($allocation))throw new InvalidArgumentException('每位参与人至少需要一件。');$cleanMembers[]=['mail_language'=>postmark_mail_language($member['mail_language']??$existingLanguages[$email]??'zh'),'email'=>$email,'name'=>$name,'address'=>$address,'quantities'=>$allocation];
    }
    foreach($totals as $i=>$n)if($n>$clean[$i]['quantity'])throw new InvalidArgumentException('“'.$clean[$i]['name'].'”分配超过总数量。');
    if($oldItems && !postmark_permissions()['remove_records'])throw new InvalidArgumentException('没有删除明细的权限。');
    foreach($oldItems as $item)$pdo->prepare('DELETE FROM postmark_pool_items WHERE id=?')->execute([$item['id']]);
    $pdo->prepare('DELETE FROM postmark_pool_members WHERE letter_id=?')->execute([$id]);
    $itemUnits=[];
    foreach($clean as $i=>$item){
        $itemId=$item['id'];if(!$itemId){$pdo->prepare('INSERT INTO postmark_pool_items(letter_id,name,stamp_name,stamp_number,mailing_mode,quantity) VALUES(?,?,?,?,?,?)')->execute([$id,$item['name'],$item['stamp_name'],$item['stamp_number'],$item['mailing_mode'],$item['quantity']]);$itemId=(int)$pdo->lastInsertId();}else $pdo->prepare('UPDATE postmark_pool_items SET quantity=? WHERE id=?')->execute([$item['quantity'],$itemId]);
        $s=$pdo->prepare('SELECT id FROM postmark_units WHERE item_id=? ORDER BY id');$s->execute([$itemId]);$unitIds=array_map('intval',$s->fetchAll(PDO::FETCH_COLUMN));
        foreach(array_slice($unitIds,$item['quantity']) as $unitId)$pdo->prepare('DELETE FROM postmark_units WHERE id=?')->execute([$unitId]);$unitIds=array_slice($unitIds,0,$item['quantity']);
        $prefix=str_replace('-','',$codeDate).'-'.$type.($item['stamp_number']!==''?'-'.$item['stamp_number']:'').'-'.$item['name'];
        $pdo->prepare('INSERT IGNORE INTO postmark_unit_sequences(prefix,next_number) VALUES(?,1)')->execute([$prefix]);$s=$pdo->prepare('SELECT next_number FROM postmark_unit_sequences WHERE prefix=? FOR UPDATE');$s->execute([$prefix]);$next=(int)$s->fetchColumn();
        while(count($unitIds)<$item['quantity']){$pdo->prepare('INSERT INTO postmark_units(letter_id,item_id,code,public_token) VALUES(?,?,?,?)')->execute([$id,$itemId,unit_allocate_code($pdo,$prefix),bin2hex(random_bytes(16))]);$unitIds[]=(int)$pdo->lastInsertId();}
        $pdo->prepare('UPDATE postmark_unit_sequences SET next_number=? WHERE prefix=?')->execute([$next,$prefix]);$itemUnits[$i]=['item_id'=>$itemId,'units'=>$unitIds,'offset'=>0];
    }
    $identityTable=pool_root_table('postmark_pool_identities');
    foreach($cleanMembers as $member){
        $pdo->prepare('INSERT INTO '.$identityTable.'(id,email) VALUES(?,?) ON DUPLICATE KEY UPDATE email=VALUES(email)')->execute([bin2hex(random_bytes(16)),$member['email']]);$s=$pdo->prepare('SELECT id FROM '.$identityTable.' WHERE email=?');$s->execute([$member['email']]);$participant=$s->fetchColumn();
        $pdo->prepare('INSERT INTO postmark_pool_members(letter_id,participant_id,email,display_name,return_address,mail_language) VALUES(?,?,?,?,?,?)')->execute([$id,$participant,$member['email'],$member['name'],$member['address'],$member['mail_language']]);$memberId=(int)$pdo->lastInsertId();
        foreach($member['quantities'] as $i=>$q)if($q){$slot=&$itemUnits[$i];foreach(array_slice($slot['units'],$slot['offset'],$q) as $unitId)$pdo->prepare('UPDATE postmark_units SET member_id=? WHERE id=?')->execute([$memberId,$unitId]);$slot['offset']+=$q;$pdo->prepare('INSERT INTO postmark_pool_allocations(member_id,item_id,quantity) VALUES(?,?,?)')->execute([$memberId,$slot['item_id'],$q]);unset($slot);}
    }
}
