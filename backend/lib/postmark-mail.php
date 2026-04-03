<?php
declare(strict_types=1);
require_once __DIR__.'/mail-content.php';require_once __DIR__.'/postmark.php';
function postmark_mail_kind($kind): string {
    if(!is_string($kind)||!in_array($kind,['pool_return','postcard'],true))throw new InvalidArgumentException('邮件模板类型无效。');
    return $kind;
}
function postmark_mail_defaults(string $kind='postcard'): array {
    postmark_mail_kind($kind);
    $out=['enabled'=>false,'bilingual'=>false,'subject_zh'=>'信件寄送安排 - {letter_no}','body_zh'=>"{institution}，您好：\n\n信件 {letter_no} 已安排寄送。主题 / 所求邮戳：{postmark}。\n本邮件仅为寄送安排通知，不代表已经投递或回收。\n如需联系或补充邮寄要求，请直接回复。\n\n{site_name}",'subject_en'=>'Mailing plan - {letter_no}','body_en'=>"Hello {institution},\n\nMail {letter_no} is being prepared for mailing. Subject / requested postmark: {postmark}.\nThis is a mailing plan, not confirmation of dispatch, delivery or return.\nPlease reply with any questions or mailing requirements.\n\n{site_name}"];
    if($kind==='postcard'){
        $out['subject_zh']='明信片寄送安排 - {letter_no}';
        $out['body_zh']="{institution}，您好：\n\n明信片 {letter_no} 已安排寄送。主题：{postmark}。\n本邮件仅为寄送安排通知，不代表已经寄出或送达。\n收到实物后，可扫描明信片上的二维码确认签收并选填留言，签收后显示回邮地址。\n\n{site_name}";
        $out['subject_en']='Postcard mailing plan - {letter_no}';
        $out['body_en']="Hello {institution},\n\nPostcard {letter_no} is being prepared for mailing. Subject: {postmark}.\nThis is a mailing plan, not confirmation of dispatch or delivery.\nAfter receiving the postcard, you may scan its QR code to confirm receipt and optionally leave a message. The return address is shown after confirmation.\n\n{site_name}";
    }else{
        $out['subject_zh']='拼车求戳信已回收 - {letter_no}';
        $out['body_zh']="{participant}，您好：\n\n您参加的求戳信 {letter_no} 已于 {returned_date} 回收。\n为您分配的明细：\n{items}\n\n预计于 {expected_send_date} 寄回（这是预计安排，尚未代表实际寄出）。\n您的回信地址：\n{return_address}\n\n如需核对地址或明细，请直接回复邮件。\n\n{site_name}";
        $out['subject_en']='Shared postmark request returned - {letter_no}';
        $out['body_en']="Hello {participant},\n\nYour shared postmark request {letter_no} was returned on {returned_date}.\nYour items:\n{items}\n\nExpected onward mailing date: {expected_send_date}. This is an estimate, not confirmation of dispatch.\nYour return address:\n{return_address}\n\nPlease reply to check your address or items.\n\n{site_name}";
    }
    foreach(['ja','fr','ru'] as $lang){$out['subject_'.$lang]=$out['subject_en'];$out['body_'.$lang]=$out['body_en'];}
    return site_mail_templates($out);
}
function postmark_mail_settings(PDO $pdo,string $kind='postcard'): array {
    $out=postmark_mail_defaults($kind);$settings=$pdo->query('SELECT mail_enabled,bilingual FROM postmark_settings WHERE id=1')->fetch();if($settings){$out['enabled']=(bool)$settings['mail_enabled'];$out['bilingual']=(bool)$settings['bilingual'];}
    $query=$pdo->prepare('SELECT language,subject,body FROM postmark_mail_templates WHERE record_kind=?');$query->execute([$kind]);
    foreach($query as $row){if(!in_array($row['language'],['zh','en','ja','fr','ru'],true))continue;$out['subject_'.$row['language']]=$row['subject'];$out['body_'.$row['language']]=$row['body'];}return site_mail_templates($out);
}
function postmark_mail_schedule(PDO $pdo,int $id): void {
    $settings=postmark_mail_settings($pdo);if(!$settings['enabled']||empty(app_config()['mail']['enabled']))throw new InvalidArgumentException('寄信通知或 SMTP 尚未启用。');
    $pdo->beginTransaction();try{
        $letter=postmark_get($pdo,$id,true);if($letter['record_kind']!=='postcard')throw new InvalidArgumentException('求戳信不向收件机构发信，请在回收后通知拼车用户。');$s=$pdo->prepare('SELECT status FROM postmark_notifications WHERE letter_id=?');$s->execute([$id]);if($s->fetchColumn()){$pdo->commit();return;}
        if($letter['notification_email']===''){$pdo->commit();return;}
        $settings=postmark_mail_settings($pdo,$letter['record_kind']);
        $language='zh';$values=['{institution}'=>$letter['institution_name'],'{letter_no}'=>$letter['letter_no'],'{postmark}'=>$letter['requested_postmark']?:$letter['postcard_subject'],'{site_name}'=>app_config()['app']['site_name']??'求戳信管理系统'];
        $subject=strtr($settings['subject_'.$language],$values);$body=site_mail_template_body($settings,$language,$values);
        $pdo->prepare("INSERT INTO postmark_notifications(letter_id,email,language,subject,body,status) VALUES(?,?,?,?,?,'pending')")->execute([$id,$letter['notification_email'],$language,$subject,$body]);$pdo->commit();
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function postmark_mail_dispatch(PDO $pdo,int $id): void {
    if(postmark_get($pdo,$id)['record_kind']!=='postcard')throw new InvalidArgumentException('求戳信不向收件机构发信。');
    if(!postmark_mail_settings($pdo)['enabled']||empty(app_config()['mail']['enabled']))return;
    $s=$pdo->prepare("UPDATE postmark_notifications SET status='sending',attempts=attempts+1,attempted_at=UTC_TIMESTAMP(),last_error='' WHERE letter_id=? AND status='pending'");$s->execute([$id]);if(!$s->rowCount())return;
    $s=$pdo->prepare('SELECT * FROM postmark_notifications WHERE letter_id=?');$s->execute([$id]);$notice=$s->fetch();$mail=null;$connected=false;
    try{require_once __DIR__.'/mailer.php';$mail=create_mailer(site_mail_config());if($mail->Mailer==='smtp'&&!$mail->smtpConnect())throw new RuntimeException('SMTP_CONNECT_FAILED');$connected=true;$mail->addAddress($notice['email']);$mail->Subject=$notice['subject'];$mail->Body=site_mail_body($notice['body'],$notice['language']);$mail->isHTML(false);if(!$mail->send())throw new RuntimeException('MAIL_SEND_FAILED');$status='sent';$error='';}
    catch(Throwable $e){$status=$connected?'unknown':'failed';$error=$connected?'提交结果不确定，请核查邮箱后再重试。':'邮件连接或认证失败，尚未提交。';}finally{if($mail)$mail->smtpClose();}
    $pdo->prepare("UPDATE postmark_notifications SET status=?,last_error=?,sent_at=IF(?='sent',UTC_TIMESTAMP(),NULL) WHERE letter_id=? AND status='sending'")->execute([$status,$error,$status,$id]);
}
