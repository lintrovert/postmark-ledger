<?php
declare(strict_types=1);
require_once __DIR__.'/postmark-mail.php';

require_once __DIR__.'/pool-data.php';
require_once __DIR__.'/unit-state.php';
function pool_mail_items(array $units,string $language): string {
    $labels=[
        'zh'=>['已收到','遗失','损坏','补寄','缺失，待补收'],
        'en'=>['Received','Lost','Damaged','Replacement','Missing, awaiting receipt'],
        'ja'=>['受取済み','紛失','破損','再送','未着・受取待ち'],
        'fr'=>['Reçu','Perdu','Endommagé','Réexpédition','Manquant, en attente'],
        'ru'=>['Получено','Утеряно','Повреждено','Повторная отправка','Отсутствует, ожидается']
    ];
    $states=['received'=>0,'lost'=>1,'damaged'=>2,'resend'=>3];
    $lines=[];
    foreach ($units as $unit) $lines[]=$unit['code'].' — '.$labels[$language][$states[$unit['origin_status']]??4];
    return implode("\n",$lines);
}
function pool_preview(PDO $pdo,int $id): array {
    $data=pool_read($pdo,$id);$letter=$data['letter'];
    if($data['managed_count']&&!$data['plan']['inventory_closed'])throw new InvalidArgumentException('请先完成本包明细核对并结束整封核收，再通知参与人。');
    if(!$letter['returned_date'])throw new InvalidArgumentException('请先明确登记求戳信已回收。');
    if(!$data['expected_send_date']||$data['expected_send_date']<date('Y-m-d')||$data['expected_send_date']<$letter['returned_date'])throw new InvalidArgumentException('请填写不早于今天和回收日期的预计寄回日期。');
    if(!$data['members'])throw new InvalidArgumentException('尚未添加参与人。');
    $templates=postmark_mail_settings($pdo,'pool_return');$notices=[];
    foreach($data['members'] as $member){
        $s=$pdo->prepare('SELECT email,subject,body,status,mail_language FROM postmark_pool_notices WHERE member_id=?');$s->execute([$member['id']]);$existing=$s->fetch();
        if($existing){$notices[]=['member_id'=>$member['id']]+$existing;continue;}
        $units=array_filter($data['units'],fn($unit)=>$unit['member_id']===$member['id'] && $unit['mailing_mode']!=='direct');
        if (!$units) continue;
        $lang=$member['mail_language'];
        $values=['{participant}'=>$member['display_name'],'{letter_no}'=>$letter['letter_no'],'{items}'=>pool_mail_items($units,$lang),'{returned_date}'=>$letter['returned_date'],'{expected_send_date}'=>$data['expected_send_date'],'{return_address}'=>$member['return_address'],'{site_name}'=>app_config()['app']['site_name']??'求戳信管理系统'];
        $subject=strtr($templates['subject_'.$lang],$values);if(mb_strlen($subject)>255||preg_match('/[\r\n]/',$subject))throw new InvalidArgumentException('展开后的邮件主题过长或包含换行，请调整模板。');
        $notices[]=['member_id'=>$member['id'],'email'=>$member['email'],'subject'=>$subject,'body'=>site_mail_template_body($templates,$lang,$values,['{items}'=>pool_mail_items($units,site_mail_secondary_language($lang))]),'mail_language'=>$lang,'status'=>'draft'];
    }
    if(!$notices)throw new InvalidArgumentException('没有需要统一回寄通知的参与人；实寄件不走此通知流程。');
    $preview=['revision'=>$letter['revision'],'notices'=>$notices];
    $preview['digest']=hash('sha256',json_encode($preview,JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR));
    return $preview;
}
function pool_queue(PDO $pdo,int $id,array $input): array {
    if(!postmark_permissions()['notifications']||!postmark_mail_settings($pdo)['enabled']||empty(app_config()['mail']['enabled']))throw new InvalidArgumentException('请先启用邮件通知和 SMTP。');
    if(($input['confirmed']??false)!==true)throw new InvalidArgumentException('请预览并明确确认通知参与人。');
    $pdo->beginTransaction();try{
        $letter=pool_letter($pdo,$id,true);if(($input['revision']??null)!==$letter['revision'])throw new PostmarkConflict('明细或日期已变化，请重新预览。');
        $preview=pool_preview($pdo,$id);
        if(!is_string($input['preview_digest']??null)||!hash_equals($preview['digest'],$input['preview_digest']))throw new PostmarkConflict('通知内容或模板已变化，请重新预览后确认。');
        foreach($preview['notices'] as $notice)if($notice['status']==='draft')$pdo->prepare('INSERT INTO postmark_pool_notices(member_id,email,subject,body,mail_language) VALUES(?,?,?,?,?)')->execute([$notice['member_id'],$notice['email'],$notice['subject'],$notice['body'],$notice['mail_language']]);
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
        $mail->addAddress($notice['email']);site_mail_message($mail,$notice['subject'],$notice['body'],$notice['mail_language']);if(!$mail->send())throw new RuntimeException('MAIL_SEND_FAILED');$status='sent';$error='';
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
        if($identity['claimed_owner']!==null&&$identity['claimed_owner']!==pool_owner())throw new PostmarkConflict('此邮箱的合寄身份已关联其他账号，请联系管理员核查。');
        $pdo->prepare('UPDATE '.$table.' SET claimed_owner=? WHERE id=?')->execute([pool_owner(),$identity['id']]);$pdo->commit();return $identity['id'];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
