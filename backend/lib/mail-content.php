<?php
declare(strict_types=1);

function site_mail_old_footer(string $language='zh'): string {
    return ['zh'=>'这是一封系统自动发送邮件，如有查询请直接回复邮件。','en'=>'This is an automatically generated email. If you have any questions, please reply directly to this email.','ja'=>'このメールはシステムにより自動送信されています。お問い合わせは、このメールに直接ご返信ください。','fr'=>'Ce message est envoyé automatiquement. Pour toute question, veuillez répondre directement à cet e-mail.','ru'=>'Это письмо отправлено автоматически. Если у вас есть вопросы, ответьте непосредственно на это письмо.'][$language]??site_mail_old_footer('zh');
}

function site_mail_footer(string $language='zh'): string {
    $notes=[
        'zh'=>'这是一封系统自动发送邮件，如有疑问请联系网站管理员',
        'en'=>'This is an automated email. For questions, please contact the site administrator',
        'ja'=>'このメールは自動送信されています。ご不明な点はサイト管理者までお問い合わせください',
        'fr'=>'Ce message est envoyé automatiquement. Pour toute question, contactez l’administration du site',
        'ru'=>'Это автоматическое письмо. Если у вас есть вопросы, обратитесь к администратору сайта',
    ];
    $language=isset($notes[$language])?$language:'zh';
    return $notes[$language].(in_array($language,['zh','ja'],true)?'。':'.');
}

function site_mail_strip_footer(string $body): string {
    $footers=['这是系统自动发送邮件，如有查询请直接回复邮件。','这是一封系统自动发送邮件，如有查询请直接回复邮件','这是系统自动发送邮件，如有查询请直接回复邮件','This is an automated email. If you have any questions, please reply directly to this email.'];
    foreach(['zh','en','ja','fr','ru'] as $lang){
        $footer=site_mail_footer($lang);
        $footers[]=$footer;
        $footers[]=site_mail_old_footer($lang);
        // Saved templates and queued messages may still contain the parenthesized address.
        $footers[]=mb_substr($footer,0,-1,'UTF-8').(in_array($lang,['zh','ja'],true)?'（admin@npcteam.com）。':' (admin@npcteam.com).');
    }
    $body=rtrim($body);
    do {
        $removed=false;
        foreach($footers as $footer)if(str_ends_with($body,$footer)){$body=rtrim(substr($body,0,-strlen($footer)));$removed=true;break;}
    } while($removed);
    return $body;
}

function site_mail_secondary_language(string $language): string {return $language==='zh'?'en':'zh';}

function site_mail_templates(array $templates): array {
    foreach(['zh','en','ja','fr','ru'] as $language){
        $key='body_'.$language;
        if(isset($templates[$key]))$templates[$key]=site_mail_strip_footer($templates[$key])."\n\n".site_mail_footer($language);
    }
    return $templates;
}

function site_mail_body(string $body,string $language='zh'): string {
    $secondary=site_mail_secondary_language($language);
    $heading=$secondary==='en'?'English':'中文';
    if(str_contains($body,"\n\n--------------------\n".$heading."\n\n")&&str_ends_with(rtrim($body),site_mail_footer($secondary)))return rtrim($body);
    return site_mail_strip_footer($body)."\n\n".site_mail_footer($language);
}

function site_mail_template_body(array $templates,string $language,array $values,array $secondaryValues=[]): string {
    $body=site_mail_body(strtr($templates['body_'.$language],$values),$language);
    if(empty($templates['bilingual']))return $body;
    $secondary=site_mail_secondary_language($language);
    $heading=$secondary==='en'?'English':'中文';
    $translation=site_mail_body(strtr($templates['body_'.$secondary],array_replace($values,$secondaryValues)),$secondary);
    return $body."\n\n--------------------\n".$heading."\n\n".$translation;
}

/** Compose both MIME alternatives after expanding the plain-text template. */
function site_mail_message(object $mail,string $subject,string $body,string $language='zh'): void {
    $escape=static fn(string $s): string=>htmlspecialchars($s,ENT_QUOTES|ENT_SUBSTITUTE,'UTF-8');
    $sections=preg_split('/(\n\n--------------------\n(?:English|中文)\n\n)/',str_replace("\r\n","\n",$body),-1,PREG_SPLIT_DELIM_CAPTURE);
    $parts=[];$html='';
    foreach($sections as $index=>$section){
        if($index%2){$parts[]=$section;$html.='<hr style="border:0;border-top:1px solid #cfe0d5"><p><strong>'.$escape(trim(str_replace('-','',$section))).'</strong></p>';continue;}
        $section=site_mail_strip_footer($section);
        $parts[]=$section;
        foreach(preg_split('/\n\s*\n/',$section,-1,PREG_SPLIT_NO_EMPTY) as $p){
            $safe=nl2br($escape($p),false);
            if(preg_match('~^(https?://[^/\s]+)/(verify-email|password-reset)#[^\s]+$~D',$p,$match) && function_exists('website_url') && $match[1]===website_url()){
                $label=$match[2]==='verify-email'?'验证邮箱':'设置新密码';
                $safe='<a href="'.$escape($p).'" style="display:inline-block;padding:11px 20px;background:#00843d;color:#fff;font-weight:bold;text-decoration:none;border-radius:6px">'.$label.'</a>';
            }
            $html.='<p style="margin:0 0 16px;line-height:1.65;overflow-wrap:anywhere">'.$safe.'</p>';
        }
    }
    $footer=site_mail_footer($language);
    $address='admin@npcteam.com';
    $contact=['zh'=>'网站管理员','en'=>'site administrator','ja'=>'サイト管理者','fr'=>'l’administration du site','ru'=>'администратору сайта'][$language]??'网站管理员';
    $footerHtml=str_replace($escape($contact),'<a href="mailto:'.$address.'" style="color:#006b32">'.$escape($contact).'</a>',$escape($footer));
    $brand='求戳信管理系统 · Powered By NPCTeam';
    $mail->Subject=$subject;
    $mail->AltBody=implode('',$parts)."\n\n".$footer."\n".$address."\n".$brand." · https://www.npcteam.com";
    $mail->isHTML(true);
    $lang=$escape($language);
    $title=$escape($subject);
    $mail->Body=<<<HTML
<!doctype html>
<html lang="$lang"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;background:#f1f5f2;color:#17392e;font:16px Arial,sans-serif">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:28px 10px">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;background:white;border:1px solid #ccded3;border-top:5px solid #00843d;border-radius:12px;overflow:hidden">
    <tr><td align="left" style="padding:24px;background:#e2eee4"><h1 style="color:#153c32;font-size:24px;line-height:1.4;margin:0;overflow-wrap:anywhere">$title</h1></td></tr>
    <tr><td align="left" style="padding:24px 24px 10px">$html</td></tr>
    <tr><td align="left" style="padding:18px 24px;background:#f5f8f5;border-top:1px solid #d7e5da;color:#4c6256;font-size:13px;line-height:1.65">
      $footerHtml<br>求戳信管理系统 · <a href="https://www.npcteam.com" style="color:#006b32;font-weight:bold">Powered By NPCTeam</a>
    </td></tr>
  </table>
</td></tr></table></body></html>
HTML;
}
