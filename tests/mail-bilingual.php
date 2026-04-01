<?php
declare(strict_types=1);
require __DIR__.'/../backend/lib/reply-plans.php';
function app_config(): array {return ['app'=>['site_name'=>'Test'],'wavelog'=>['callsign'=>'TEST1']];}
$checks=0;
function check_mail(bool $ok,string $message): void {global $checks;$checks++;if(!$ok)throw new RuntimeException($message);}
foreach(['zh','en','ja','fr','ru'] as $language){
    $secondary=site_mail_secondary_language($language);
    $values=['{callsign}'=>'K1TEST','{card_id}'=>'CARD1','{station}'=>'TEST1','{site_name}'=>'Test','{dispatch_by}'=>'2026-12-01','{planned_date}'=>'2026-12-01','{qso_date}'=>'2026-11-01','{schedule}'=>reply_mail_schedule($language,'2026-12-01')];
    foreach([notification_defaults(),reply_defaults()] as $templates){
        check_mail(str_ends_with($templates['body_'.$language],site_mail_footer($language)),'Default editable body includes footer');
        check_mail(site_mail_templates($templates)===$templates,'Template normalization idempotent');
        $single=site_mail_template_body($templates,$language,$values);
        check_mail(!str_contains($single,'--------------------'),'Default is single-language');
        check_mail(str_ends_with($single,site_mail_footer($language)),'Localized footer');
        $templates['bilingual']=true;
        $paired=site_mail_template_body($templates,$language,$values,['{schedule}'=>reply_mail_schedule($secondary,'2026-12-01')]);
        check_mail(substr_count($paired,site_mail_footer($language))===1,'Primary footer exactly once');
        check_mail(substr_count($paired,site_mail_footer($secondary))===1,'Secondary footer exactly once');
        check_mail(str_ends_with($paired,site_mail_footer($secondary)),'Secondary version last');
        check_mail(site_mail_body($paired,$language)===$paired,'Transport preserves paired snapshot');
        check_mail(!preg_match('/\{[a-z_]+\}/',$paired),'All variables resolved');
        check_mail(strpos($paired,site_mail_footer($language))<strpos($paired,site_mail_footer($secondary)),'Language ordering');
        $templates['body_'.$secondary]='CUSTOM {callsign}';
        check_mail(str_contains(site_mail_template_body($templates,$language,$values),'CUSTOM K1TEST'),'Uses saved secondary template');
    }
    check_mail(site_mail_body(site_mail_body('Text',$language),$language)===site_mail_body('Text',$language),'Single idempotence');
    check_mail(reply_mail_schedule($language,'')!==reply_mail_schedule($language,'2026-12-01'),'Pending and scheduled text');
}
check_mail(site_mail_footer('zh')==='这是一封系统自动发送邮件，如有查询请直接回复邮件。','Exact Chinese footer');
check_mail(substr_count(site_mail_body("Body\n\n这是系统自动发送邮件，如有查询请直接回复邮件。"),'自动发送邮件')===1,'Legacy footer replaced');
check_mail(site_mail_strip_footer('Body'."\n\n".'这是一封系统自动发送邮件，如有查询请直接回复邮件')==='Body','Missing punctuation normalized');
echo 'PASS: '.$checks." bilingual rendering, five languages, custom templates, variable substitution, footer normalization and snapshot idempotence checks. No email sent.\n";
