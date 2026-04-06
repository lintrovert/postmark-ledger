<?php
declare(strict_types=1);
require_once __DIR__.'/postmark-mail.php';

function pool_owner(): string {return $GLOBALS['platform_tenant']['id']??'root';}
function pool_root_table(string $table): string {
    if(!in_array($table,['postmark_pool_identities','postmark_pool_shares'],true))throw new LogicException('Invalid shared table');
    $name=$GLOBALS['platform_root_config']['db']['database'];
    if(!is_string($name)||!preg_match('/^[a-zA-Z0-9_]+$/D',$name))throw new RuntimeException('Invalid root schema');
    return '`'.$name.'`.`'.$table.'`';
}
function pool_email($email): string {
    if(!is_string($email)||strlen($email)>254)throw new InvalidArgumentException('请填写有效的拼车用户邮箱。');
    $email=strtolower(trim($email));
    if(!filter_var($email,FILTER_VALIDATE_EMAIL))throw new InvalidArgumentException('请填写有效的拼车用户邮箱。');
    return $email;
}
function pool_text($value,int $max,string $label,bool $required=true): string {
    if(!is_string($value)||mb_strlen($value)>$max||str_contains($value,"\0")||($required&&trim($value)===''))throw new InvalidArgumentException($label.'不能为空或超过长度限制。');
    return trim($value);
}
function pool_quantity($value,bool $zero=false): int {
    if(!is_int($value)||$value<($zero?0:1)||$value>100000)throw new InvalidArgumentException('数量须为'.($zero?'0':'1').'–100000 的整数。');
    return $value;
}
function pool_letter(PDO $pdo,int $id,bool $lock=false): array {
    $letter=postmark_get($pdo,$id,$lock);
    if($letter['record_kind']!=='postmark')throw new InvalidArgumentException('只有求戳信可以登记拼车。');
    return $letter;
}
function pool_read(PDO $pdo,int $id): array {
    $letter=pool_letter($pdo,$id);
    $s=$pdo->prepare('SELECT id,name,quantity,received_quantity FROM postmark_pool_items WHERE letter_id=? ORDER BY id');$s->execute([$id]);$items=$s->fetchAll();
    foreach($items as &$item){$item['id']=(int)$item['id'];$item['quantity']=(int)$item['quantity'];$item['received_quantity']=$item['received_quantity']===null?null:(int)$item['received_quantity'];$item['allocated']=0;}unset($item);
    $s=$pdo->prepare("SELECT m.*,n.status AS notice_status,n.last_error,n.sent_at,n.attempts,(n.status='sending' AND n.attempted_at<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 5 MINUTE)) AS stale FROM postmark_pool_members m LEFT JOIN postmark_pool_notices n ON n.member_id=m.id WHERE m.letter_id=? ORDER BY m.id");$s->execute([$id]);$members=$s->fetchAll();
    $s=$pdo->prepare('SELECT a.member_id,a.item_id,a.quantity FROM postmark_pool_allocations a JOIN postmark_pool_members m ON m.id=a.member_id WHERE m.letter_id=?');$s->execute([$id]);$allocations=$s->fetchAll();
    $locked=false;
    foreach($members as &$member){$member['id']=(int)$member['id'];$member['user_id']='P-'.$member['participant_id'];$member['allocations']=[];$member['stale']=(bool)$member['stale'];if($member['notice_status'])$locked=true;
        foreach($allocations as $a)if((int)$a['member_id']===$member['id'])$member['allocations'][]=['item_id'=>(int)$a['item_id'],'quantity'=>(int)$a['quantity']];
    }unset($member);
    foreach($items as &$item){foreach($allocations as $a)if((int)$a['item_id']===$item['id'])$item['allocated']+=(int)$a['quantity'];$item['retained']=$item['quantity']-$item['allocated'];}unset($item);
    $s=$pdo->prepare('SELECT COUNT(*) FROM postmark_dispatch_entries e JOIN postmark_pool_members m ON m.id=e.member_id WHERE m.letter_id=?');$s->execute([$id]);$locked=$locked||(bool)$s->fetchColumn();
    $s=$pdo->prepare('SELECT expected_send_date FROM postmark_pool_plans WHERE letter_id=?');$s->execute([$id]);$date=$s->fetchColumn();
    return ['letter'=>$letter,'items'=>$items,'members'=>$members,'member_count'=>count($members),'expected_send_date'=>$date?:null,'locked'=>$locked,'mail_enabled'=>postmark_permissions()['notifications']&&!empty(app_config()['mail']['enabled'])&&postmark_mail_settings($pdo)['enabled']];
}
function pool_forget_shares(PDO $pdo,int $id): void {
    $pdo->prepare('DELETE FROM '.pool_root_table('postmark_pool_shares').' WHERE owner=? AND letter_id=?')->execute([pool_owner(),$id]);
}
function pool_sync_shares(PDO $pdo,int $id): void {
    $data=pool_read($pdo,$id);pool_forget_shares($pdo,$id);
    $insert=$pdo->prepare('INSERT INTO '.pool_root_table('postmark_pool_shares').'(owner,letter_id,participant_id,payload) VALUES(?,?,?,?)');
    foreach($data['members'] as $member){
        $items=[];foreach($member['allocations'] as $a)foreach($data['items'] as $item)if($a['item_id']===$item['id'])$items[]=['name'=>$item['name'],'quantity'=>$a['quantity']];
        // Explicit participant projection: never include tokens, other members, private notes or organizer addresses.
        $payload=['letter_no'=>$data['letter']['letter_no'],'requested_postmark'=>$data['letter']['requested_postmark'],'sent_date'=>$data['letter']['sent_date'],'returned_date'=>$data['letter']['returned_date'],'expected_send_date'=>$data['expected_send_date'],'display_name'=>$member['display_name'],'email'=>$member['email'],'return_address'=>$member['return_address'],'items'=>$items,'notice_status'=>$member['notice_status']];
        $s=$pdo->prepare('SELECT b.batch_no,b.status,b.sent_date,b.tracking_number FROM postmark_dispatch_batches b JOIN postmark_dispatch_entries e ON e.batch_id=b.id WHERE e.member_id=?');$s->execute([$member['id']]);$payload['dispatch']=$s->fetch()?:null;
        $insert->execute([pool_owner(),$id,$member['participant_id'],json_encode($payload,JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR)]);
    }
}
function pool_save(PDO $pdo,int $id,array $input): array {
    $pdo->beginTransaction();try{
        $letter=pool_letter($pdo,$id,true);
        if(($input['revision']??null)!==$letter['revision'])throw new PostmarkConflict('资料已更新，请重新读取后再保存拼车明细。');
        if(pool_read($pdo,$id)['locked'])throw new PostmarkConflict('已安排回收通知，明细和地址已锁定，不能覆盖已通知的内容。');
        $items=$input['items']??[];$members=$input['members']??[];
        if(!is_array($items)||!array_is_list($items)||count($items)>50||!is_array($members)||!array_is_list($members)||count($members)>100)throw new InvalidArgumentException('每封信最多 50 种、100 位拼车用户。');
        $date=postmark_date($input['expected_send_date']??null);
        if($date&&$letter['returned_date']&&$date<$letter['returned_date'])throw new InvalidArgumentException('预计寄回日期不能早于回收日期。');
        $cleanItems=[];$names=[];
        foreach($items as $item){
            if(!is_array($item))throw new InvalidArgumentException('种类格式无效。');
            $name=pool_text($item['name']??null,160,'种类名称');$key=mb_strtolower($name);
            if(isset($names[$key]))throw new InvalidArgumentException('种类名称不可重复。');$names[$key]=true;
            $quantity=pool_quantity($item['quantity']??null);$received=$item['received_quantity']??null;
            if($received!==null){$received=pool_quantity($received,true);if(!$letter['returned_date'])throw new InvalidArgumentException('请先登记回收，再核对实收数量。');if($received>$quantity)throw new InvalidArgumentException('实收数量不能超过总数量，请先核对总数量。');}
            $cleanItems[]=['name'=>$name,'quantity'=>$quantity,'received_quantity'=>$received];
        }
        $cleanMembers=[];$emails=[];$totals=array_fill(0,count($cleanItems),0);
        foreach($members as $member){
            if(!is_array($member))throw new InvalidArgumentException('拼车用户格式无效。');
            $email=pool_email($member['email']??null);if(isset($emails[$email]))throw new InvalidArgumentException('同一封信不能重复添加同一邮箱。');$emails[$email]=true;
            $name=pool_text($member['display_name']??null,128,'用户姓名');$address=pool_text($member['return_address']??null,2000,'回信地址');$allocation=$member['quantities']??null;
            if(!is_array($allocation)||!array_is_list($allocation)||count($allocation)!==count($cleanItems))throw new InvalidArgumentException('用户分配与种类不一致。');
            $sum=0;foreach($allocation as $i=>$q){$q=pool_quantity($q,true);$totals[$i]+=$q;$sum+=$q;}
            if(!$sum)throw new InvalidArgumentException('每位拼车用户至少需要一张。');
            $cleanMembers[]=['email'=>$email,'name'=>$name,'address'=>$address,'quantities'=>$allocation];
        }
        foreach($totals as $i=>$total)if($total>$cleanItems[$i]['quantity'])throw new InvalidArgumentException('“'.$cleanItems[$i]['name'].'”的分配数量超过总数量。');
        $pdo->prepare('DELETE FROM postmark_pool_members WHERE letter_id=?')->execute([$id]);
        $pdo->prepare('DELETE FROM postmark_pool_items WHERE letter_id=?')->execute([$id]);
        $itemIds=[];foreach($cleanItems as $item){$pdo->prepare('INSERT INTO postmark_pool_items(letter_id,name,quantity,received_quantity) VALUES(?,?,?,?)')->execute([$id,$item['name'],$item['quantity'],$item['received_quantity']]);$itemIds[]=(int)$pdo->lastInsertId();}
        $identityTable=pool_root_table('postmark_pool_identities');
        foreach($cleanMembers as $member){
            $participant=bin2hex(random_bytes(16));
            $pdo->prepare('INSERT INTO '.$identityTable.'(id,email) VALUES(?,?) ON DUPLICATE KEY UPDATE email=VALUES(email)')->execute([$participant,$member['email']]);
            $s=$pdo->prepare('SELECT id FROM '.$identityTable.' WHERE email=?');$s->execute([$member['email']]);$participant=$s->fetchColumn();
            $pdo->prepare('INSERT INTO postmark_pool_members(letter_id,participant_id,email,display_name,return_address) VALUES(?,?,?,?,?)')->execute([$id,$participant,$member['email'],$member['name'],$member['address']]);$memberId=(int)$pdo->lastInsertId();
            foreach($member['quantities'] as $i=>$q)if($q)$pdo->prepare('INSERT INTO postmark_pool_allocations(member_id,item_id,quantity) VALUES(?,?,?)')->execute([$memberId,$itemIds[$i],$q]);
        }
        $pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,expected_send_date) VALUES(?,?) ON DUPLICATE KEY UPDATE expected_send_date=VALUES(expected_send_date)')->execute([$id,$date]);
        $pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$id]);pool_sync_shares($pdo,$id);$pdo->commit();return pool_read($pdo,$id);
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function pool_preview(PDO $pdo,int $id): array {
    $data=pool_read($pdo,$id);$letter=$data['letter'];
    if($data['managed_count']&&!$data['plan']['inventory_closed'])throw new InvalidArgumentException('请先完成本包明细核对并结束整封核收，再通知参与人。');
    if(!$letter['returned_date'])throw new InvalidArgumentException('请先明确登记求戳信已回收。');
    if(!$data['expected_send_date']||$data['expected_send_date']<date('Y-m-d')||$data['expected_send_date']<$letter['returned_date'])throw new InvalidArgumentException('请填写不早于今天和回收日期的预计寄回日期。');
    if(!$data['members'])throw new InvalidArgumentException('尚未添加拼车用户。');
    foreach($data['items'] as $item)if($item['received_quantity']===null||$item['received_quantity']<$item['allocated'])throw new InvalidArgumentException('请核对全部实收数量；实收不足时，请先调整用户分配。');
    $templates=postmark_mail_settings($pdo,'pool_return');$notices=[];
    foreach($data['members'] as $member){
        $s=$pdo->prepare('SELECT email,subject,body,status FROM postmark_pool_notices WHERE member_id=?');$s->execute([$member['id']]);$existing=$s->fetch();
        if($existing){$notices[]=['member_id'=>$member['id']]+$existing;continue;}
        $lines=[];foreach($member['allocations'] as $a)foreach($data['items'] as $item)if($a['item_id']===$item['id'])$lines[]=$item['name'].' × '.$a['quantity'];
        $values=['{participant}'=>$member['display_name'],'{letter_no}'=>$letter['letter_no'],'{items}'=>implode("\n",$lines),'{returned_date}'=>$letter['returned_date'],'{expected_send_date}'=>$data['expected_send_date'],'{return_address}'=>$member['return_address'],'{site_name}'=>app_config()['app']['site_name']??'求戳信管理系统'];
        $subject=strtr($templates['subject_zh'],$values);if(mb_strlen($subject)>255||preg_match('/[\r\n]/',$subject))throw new InvalidArgumentException('展开后的邮件主题过长或包含换行，请调整模板。');
        $notices[]=['member_id'=>$member['id'],'email'=>$member['email'],'subject'=>$subject,'body'=>site_mail_template_body($templates,'zh',$values),'status'=>'draft'];
    }
    if(!$notices)throw new InvalidArgumentException('没有需要统一回寄通知的参与人；实寄件不走此通知流程。');
    $preview=['revision'=>$letter['revision'],'notices'=>$notices];
    $preview['digest']=hash('sha256',json_encode($preview,JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR));
    return $preview;
}
function pool_queue(PDO $pdo,int $id,array $input): array {
    if(!postmark_permissions()['notifications']||!postmark_mail_settings($pdo)['enabled']||empty(app_config()['mail']['enabled']))throw new InvalidArgumentException('请先启用邮件通知和 SMTP。');
    if(($input['confirmed']??false)!==true)throw new InvalidArgumentException('请预览并明确确认通知拼车用户。');
    $pdo->beginTransaction();try{
        $letter=pool_letter($pdo,$id,true);if(($input['revision']??null)!==$letter['revision'])throw new PostmarkConflict('明细或日期已变化，请重新预览。');
        $preview=pool_preview($pdo,$id);
        if(!is_string($input['preview_digest']??null)||!hash_equals($preview['digest'],$input['preview_digest']))throw new PostmarkConflict('通知内容或模板已变化，请重新预览后确认。');
        foreach($preview['notices'] as $notice)if($notice['status']==='draft')$pdo->prepare('INSERT INTO postmark_pool_notices(member_id,email,subject,body) VALUES(?,?,?,?)')->execute([$notice['member_id'],$notice['email'],$notice['subject'],$notice['body']]);
        pool_sync_shares($pdo,$id);$pdo->commit();return pool_read($pdo,$id);
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function pool_dispatch(PDO $pdo,int $id,int $memberId,bool $retry=false,bool $confirmed=false): array {
    if(!postmark_permissions()['notifications']||!postmark_mail_settings($pdo)['enabled']||empty(app_config()['mail']['enabled']))throw new InvalidArgumentException('请先启用邮件通知和 SMTP。');
    $pdo->beginTransaction();try{
        pool_letter($pdo,$id,true);
        $s=$pdo->prepare("SELECT n.*,(n.attempted_at<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 5 MINUTE)) AS stale FROM postmark_pool_notices n JOIN postmark_pool_members m ON m.id=n.member_id WHERE m.letter_id=? AND m.id=? FOR UPDATE");$s->execute([$id,$memberId]);$notice=$s->fetch();
        if(!$notice)throw new InvalidArgumentException('请先预览并安排回收通知。');
        if($retry){
            if(!in_array($notice['status'],['failed','unknown','sending'],true)||($notice['status']==='sending'&&!$notice['stale']))throw new PostmarkConflict('此通知不能重试。');
            if(in_array($notice['status'],['unknown','sending'],true)&&!$confirmed)throw new PostmarkConflict('结果不确定，请核查收件箱后明确确认重试。');
        }elseif($notice['status']!=='pending'){$pdo->commit();return pool_read($pdo,$id);}
        $pdo->prepare("UPDATE postmark_pool_notices SET status='sending',attempts=attempts+1,attempted_at=UTC_TIMESTAMP(),last_error='' WHERE member_id=?")->execute([$memberId]);$pdo->commit();
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
    $mail=null;$connected=false;
    try{
        require_once __DIR__.'/mailer.php';$mail=create_mailer(site_mail_config());if($mail->Mailer==='smtp'&&!$mail->smtpConnect())throw new RuntimeException('SMTP_CONNECT_FAILED');$connected=true;
        $mail->addAddress($notice['email']);$mail->Subject=$notice['subject'];$mail->Body=site_mail_body($notice['body'],'zh');$mail->isHTML(false);if(!$mail->send())throw new RuntimeException('MAIL_SEND_FAILED');$status='sent';$error='';
    }catch(Throwable $e){$status=$connected?'unknown':'failed';$error=$connected?'提交结果不确定，请核查邮箱后再重试。':'连接或认证失败，尚未提交。';}finally{if($mail)$mail->smtpClose();}
    $pdo->beginTransaction();try{
        pool_letter($pdo,$id,true);
        $pdo->prepare("UPDATE postmark_pool_notices SET status=?,last_error=?,sent_at=IF(?='sent',UTC_TIMESTAMP(),NULL) WHERE member_id=? AND status='sending'")->execute([$status,$error,$status,$memberId]);pool_sync_shares($pdo,$id);$pdo->commit();
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
    return pool_read($pdo,$id);
}
function pool_claim(): ?string {
    require_once __DIR__.'/email-verification.php';
    $account=admin_account(db(),app_config()['app']);
    if(!email_verification_state(db(),$account,false)['verified'])return null;
    $email=pool_email($account['email']);$pdo=platform_db();$table='postmark_pool_identities';
    $pdo->beginTransaction();try{
        $pdo->prepare('INSERT INTO '.$table.'(id,email) VALUES(?,?) ON DUPLICATE KEY UPDATE email=VALUES(email)')->execute([bin2hex(random_bytes(16)),$email]);
        $s=$pdo->prepare('SELECT id,claimed_owner FROM '.$table.' WHERE email=? FOR UPDATE');$s->execute([$email]);$identity=$s->fetch();
        if($identity['claimed_owner']!==null&&$identity['claimed_owner']!==pool_owner())throw new PostmarkConflict('此邮箱的拼车身份已关联其他账号，请联系管理员核查。');
        $pdo->prepare('UPDATE '.$table.' SET claimed_owner=? WHERE id=?')->execute([pool_owner(),$identity['id']]);$pdo->commit();return $identity['id'];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
