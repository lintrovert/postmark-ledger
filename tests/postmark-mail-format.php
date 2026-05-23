<?php
declare(strict_types=1);
require __DIR__.'/../backend/lib/mailer.php';
require __DIR__.'/../backend/lib/postmark-mail.php';

function website_url(): string {return 'http://127.0.0.1:8090';}
function verify_format(bool $ok,string $label): void {if(!$ok)throw new RuntimeException($label);}
$mail=new PHPMailer\PHPMailer\PHPMailer(true);
$mail->CharSet='UTF-8';
$mail->setFrom('sender@example.test');
$mail->addAddress('recipient@example.test');
foreach(['pool_return','postcard'] as $kind){
    $templates=postmark_mail_defaults($kind);
    preg_match_all('/\{\w+\}/',$templates['body_en'],$baseline);sort($baseline[0]);
    foreach(['zh','en','ja','fr','ru'] as $language){
        $body=$templates['body_'.$language];
        preg_match_all('/\{\w+\}/',$body,$matches);sort($matches[0]);
        verify_format($matches[0]===$baseline[0],'translated placeholders');
        if($language!=='en')verify_format(site_mail_strip_footer($body)!==site_mail_strip_footer($templates['body_en']),'translated body');
        $templates['bilingual']=true;
        $body=site_mail_template_body($templates,$language,['{institution}'=>'<address>','{participant}'=>'<address>']);
        site_mail_message($mail,'Test <title>',$body,$language);
        verify_format(substr_count($mail->Body,'href="mailto:admin@npcteam.com"')===1 && substr_count($mail->Body,'href="https://www.npcteam.com"')===1,'single branded footer');
        verify_format(!str_contains(strip_tags($mail->Body),'admin@npcteam.com'),'HTML footer uses a descriptive contact link');
        if($language==='zh')verify_format(str_contains($mail->Body,'>网站管理员</a>。'),'Chinese administrator link label');
        verify_format(!str_contains($mail->Body,'<address>') && str_contains($mail->Body,'&lt;address&gt;'),'escaped customer data');
        verify_format(str_contains($mail->AltBody,'admin@npcteam.com') && str_contains($mail->AltBody,'Powered By NPCTeam'),'text alternative');
        $mail->preSend();$mime=$mail->getSentMIMEMessage();
        verify_format(str_contains($mime,'multipart/alternative') && str_contains($mime,'text/html') && str_contains($mime,'text/plain'),'multipart email');
    }
}
$link=website_url().'/password-reset#token=TEST&account=fixture';
site_mail_message($mail,'重置密码',"请设置新密码。\n\n".$link."\n\n".site_mail_old_footer('zh'));
verify_format(str_contains($mail->Body,'href="'.htmlspecialchars($link).'"') && str_contains($mail->AltBody,$link),'clickable action and plain link');
verify_format(!str_contains($mail->Body,site_mail_old_footer('zh')),'old footer stripped');
verify_format(site_mail_strip_footer("正文\n\n这是一封系统自动发送邮件，如有疑问请联系网站管理员（admin@npcteam.com）。")==='正文','parenthesized footer stripped from existing messages');
echo "PASS: HTML and plain-text MIME, footers, links, escaped content and translated templates in five languages. No delivery.\n";
