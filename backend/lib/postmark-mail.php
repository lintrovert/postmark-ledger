<?php
declare(strict_types=1);
require_once __DIR__.'/mail-content.php';require_once __DIR__.'/postmark.php';
function postmark_mail_kind($kind): string {
    if(!is_string($kind)||!in_array($kind,['pool_return','postcard'],true))throw new InvalidArgumentException('邮件模板类型无效。');
    return $kind;
}
function postmark_mail_defaults(string $kind='postcard'): array {
    postmark_mail_kind($kind);
    $out=['enabled'=>false,'bilingual'=>false];
    if($kind==='postcard'){
        $out['subject_zh']='明信片寄送安排 - {letter_no}';
        $out['body_zh']="{institution}，您好：\n\n明信片 {letter_no} 已安排寄送。主题：{postmark}。\n本邮件仅为寄送安排通知，不代表已经寄出或送达。\n收到实物后，可扫描明信片上的二维码确认签收并选填留言，签收后显示回邮地址。\n\n{site_name}";
        $out['subject_en']='Postcard mailing plan - {letter_no}';
        $out['body_en']="Hello {institution},\n\nPostcard {letter_no} is being prepared for mailing. Subject: {postmark}.\nThis is a mailing plan, not confirmation of dispatch or delivery.\nAfter receiving the postcard, you may scan its QR code to confirm receipt and optionally leave a message. The return address is shown after confirmation.\n\n{site_name}";
    }else{
        $out['subject_zh']='合寄求戳信已回收 - {letter_no}';
        $out['body_zh']="{participant}，您好：\n\n您参加的求戳信 {letter_no} 已于 {returned_date} 回收。\n为您分配的明细：\n{items}\n\n预计于 {expected_send_date} 寄回（这是预计安排，尚未代表实际寄出）。\n您的回信地址：\n{return_address}\n\n如需核对地址或明细，请直接回复邮件。\n\n{site_name}";
        $out['subject_en']='Shared postmark request returned - {letter_no}';
        $out['body_en']="Hello {participant},\n\nYour shared postmark request {letter_no} was returned on {returned_date}.\nYour items:\n{items}\n\nExpected onward mailing date: {expected_send_date}. This is an estimate, not confirmation of dispatch.\nYour return address:\n{return_address}\n\nPlease reply to check your address or items.\n\n{site_name}";
    }
    if ($kind==='postcard') {
        $out['subject_ja']='絵はがきの発送予定：{letter_no}';
        $out['body_ja']="{institution} 様\n\n絵はがき {letter_no} の発送を準備しています。テーマは「{postmark}」です。発送と配達はまだ確認されていません。\n\nお手元に届きましたら、はがきの QR コードから受け取りを登録できます。メッセージの記入は任意です。登録後に返信先の住所が表示されます。\n\n{site_name}";
        $out['subject_fr']='Préparation de votre carte postale · {letter_no}';
        $out['body_fr']="Bonjour {institution},\n\nVotre carte postale {letter_no}, sur le thème « {postmark} », est en préparation. Son expédition et sa livraison restent à confirmer.\n\nÀ réception, vous pourrez scanner le code QR de la carte pour en confirmer la réception et laisser un message si vous le souhaitez. L’adresse de retour s’affichera après confirmation.\n\n{site_name}";
        $out['subject_ru']='Открытка готовится к отправке · {letter_no}';
        $out['body_ru']="Здравствуйте, {institution}!\n\nМы готовим к отправке открытку {letter_no} на тему «{postmark}». Отправка и доставка пока не подтверждены.\n\nКогда открытка придёт, вы сможете отсканировать её QR-код, подтвердить получение и при желании оставить сообщение. После подтверждения появится обратный адрес.\n\n{site_name}";
    } else {
        $out['subject_ja']='共同で依頼した郵頼の返送品が届きました：{letter_no}';
        $out['body_ja']="{participant} 様\n\nご参加の郵頼 {letter_no} の返送品が {returned_date} に届きました。\nお申し込みの品と確認結果：\n{items}\n\nお届け先への発送予定日：{expected_send_date}（発送前の見込みです）\nお届け先：\n{return_address}\n\n住所や内訳については、このメールにご返信ください。\n\n{site_name}";
        $out['subject_fr']='Retour de la demande groupée d’oblitération · {letter_no}';
        $out['body_fr']="Bonjour {participant},\n\nNous avons reçu le retour de la demande groupée d’oblitération {letter_no} le {returned_date}.\nVoici le détail de vos pièces et leur état à réception :\n{items}\n\nNous prévoyons de vous les expédier le {expected_send_date}. Cette date reste indicative.\nVotre adresse de retour :\n{return_address}\n\nPour vérifier votre adresse ou le détail des pièces, répondez à ce message.\n\n{site_name}";
        $out['subject_ru']='Получен ответ на коллективную заявку на гашение · {letter_no}';
        $out['body_ru']="Здравствуйте, {participant}!\n\n{returned_date} мы получили ответ на коллективную заявку на гашение {letter_no}.\nВаши экземпляры и результаты проверки:\n{items}\n\nПланируем отправить их вам {expected_send_date}. Дата предварительная.\nАдрес для отправки:\n{return_address}\n\nЧтобы уточнить адрес или состав отправления, ответьте на это письмо.\n\n{site_name}";
    }
    return site_mail_templates($out);
}
function postmark_mail_settings(PDO $pdo,string $kind='postcard'): array {
    $out=postmark_mail_defaults($kind);$settings=$pdo->query('SELECT mail_enabled,bilingual FROM postmark_settings WHERE id=1')->fetch();if($settings){$out['enabled']=(bool)$settings['mail_enabled'];$out['bilingual']=(bool)$settings['bilingual'];}
    $query=$pdo->prepare('SELECT language,subject,body FROM postmark_mail_templates WHERE record_kind=?');$query->execute([$kind]);
    $englishSubject=$out['subject_en'];
    $englishBody=site_mail_strip_footer($out['body_en']);
    foreach($query as $row){
        $lang=$row['language'];
        if(!in_array($lang,['zh','en','ja','fr','ru'],true))continue;
        $formerlyEnglish=in_array($lang,['ja','fr','ru'],true);
        if(!$formerlyEnglish || $row['subject']!==$englishSubject)$out['subject_'.$lang]=$row['subject'];
        if(!$formerlyEnglish || site_mail_strip_footer(str_replace("\r\n","\n",$row['body']))!==$englishBody)$out['body_'.$lang]=$row['body'];
    }
    return site_mail_templates($out);
}
function postmark_mail_schedule(PDO $pdo,int $id): void {
    $settings=postmark_mail_settings($pdo);if(!$settings['enabled']||empty(app_config()['mail']['enabled']))throw new InvalidArgumentException('寄信通知或 SMTP 尚未启用。');
    $pdo->beginTransaction();try{
        $letter=postmark_get($pdo,$id,true);if($letter['record_kind']!=='postcard')throw new InvalidArgumentException('求戳信不向收件机构发信，请在回收后通知参与人。');$s=$pdo->prepare('SELECT status FROM postmark_notifications WHERE letter_id=?');$s->execute([$id]);if($s->fetchColumn()){$pdo->commit();return;}
        if($letter['notification_email']===''){$pdo->commit();return;}
        $settings=postmark_mail_settings($pdo,$letter['record_kind']);
        $language=postmark_mail_language($letter['mail_language']);$values=['{institution}'=>$letter['institution_name'],'{letter_no}'=>$letter['letter_no'],'{postmark}'=>$letter['requested_postmark']?:$letter['postcard_subject'],'{site_name}'=>app_config()['app']['site_name']??'求戳信管理系统'];
        $subject=strtr($settings['subject_'.$language],$values);$body=site_mail_template_body($settings,$language,$values);
        if(mb_strlen($subject)>255||preg_match('/[\r\n]/',$subject))throw new InvalidArgumentException('展开后的邮件主题过长或包含换行，请调整模板。');
        $pdo->prepare("INSERT INTO postmark_notifications(letter_id,email,language,subject,body,status) VALUES(?,?,?,?,?,'pending')")->execute([$id,$letter['notification_email'],$language,$subject,$body]);$pdo->commit();
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function postmark_mail_dispatch(PDO $pdo,int $id): void {
    if(postmark_get($pdo,$id)['record_kind']!=='postcard')throw new InvalidArgumentException('求戳信不向收件机构发信。');
    if(!postmark_mail_settings($pdo)['enabled']||empty(app_config()['mail']['enabled']))return;
    $s=$pdo->prepare("UPDATE postmark_notifications SET status='sending',attempts=attempts+1,attempted_at=UTC_TIMESTAMP(),last_error='' WHERE letter_id=? AND status='pending'");$s->execute([$id]);if(!$s->rowCount())return;
    $s=$pdo->prepare('SELECT * FROM postmark_notifications WHERE letter_id=?');$s->execute([$id]);$notice=$s->fetch();$mail=null;$connected=false;
    try{require_once __DIR__.'/mailer.php';$mail=create_mailer(site_mail_config());if($mail->Mailer==='smtp'&&!$mail->smtpConnect())throw new RuntimeException('SMTP_CONNECT_FAILED');$connected=true;$mail->addAddress($notice['email']);site_mail_message($mail,$notice['subject'],$notice['body'],$notice['language']);if(!$mail->send())throw new RuntimeException('MAIL_SEND_FAILED');$status='sent';$error='';}
    catch(Throwable $e){$status=$connected?'unknown':'failed';$error=$connected?'提交结果不确定，请核查邮箱后再重试。':'邮件连接或认证失败，尚未提交。';}finally{if($mail)$mail->smtpClose();}
    $pdo->prepare("UPDATE postmark_notifications SET status=?,last_error=?,sent_at=IF(?='sent',UTC_TIMESTAMP(),NULL) WHERE letter_id=? AND status='sending'")->execute([$status,$error,$status,$id]);
}
