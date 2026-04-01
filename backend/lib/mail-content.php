<?php
declare(strict_types=1);

function site_mail_footer(string $language='zh'): string {
    return ['zh'=>'这是一封系统自动发送邮件，如有查询请直接回复邮件。','en'=>'This is an automatically generated email. If you have any questions, please reply directly to this email.','ja'=>'このメールはシステムにより自動送信されています。お問い合わせは、このメールに直接ご返信ください。','fr'=>'Ce message est envoyé automatiquement. Pour toute question, veuillez répondre directement à cet e-mail.','ru'=>'Это письмо отправлено автоматически. Если у вас есть вопросы, ответьте непосредственно на это письмо.'][$language]??site_mail_footer('zh');
}

function site_mail_strip_footer(string $body): string {
    $footers=['这是系统自动发送邮件，如有查询请直接回复邮件。','这是一封系统自动发送邮件，如有查询请直接回复邮件','这是系统自动发送邮件，如有查询请直接回复邮件','This is an automated email. If you have any questions, please reply directly to this email.'];
    foreach(['zh','en','ja','fr','ru'] as $lang)$footers[]=site_mail_footer($lang);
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
