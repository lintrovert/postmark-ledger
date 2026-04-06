<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require __DIR__.'/../lib/postmark-mail.php';
handle_cors();header('Cache-Control:no-store');require_admin();
try{
    if(!postmark_mode()||!postmark_permissions()['notifications'])json_response(['error'=>'没有邮件配置权限。'],403);$kind=postmark_mail_kind($_GET['kind']??'postcard');$pdo=db();
    if($_SERVER['REQUEST_METHOD']==='PUT'){
        $input=read_json();if(!is_bool($input['enabled']??null)||!is_bool($input['bilingual']??null))throw new InvalidArgumentException('开关格式无效。');
        $variables=$kind==='pool_return'?['participant','letter_no','items','returned_date','expected_send_date','return_address','site_name']:['institution','letter_no','postmark','site_name'];
        foreach(['zh','en','ja','fr','ru'] as $lang)foreach(['subject'=>200,'body'=>16000] as $field=>$limit){$value=$input[$field.'_'.$lang]??'';if(!is_string($value)||trim($value)===''||mb_strlen($value)>$limit||str_contains($value,"\0")||($field==='subject'&&preg_match('/[\r\n]/',$value)))throw new InvalidArgumentException('主题或正文无效。');preg_match_all('/\{([^{}]+)\}/',$value,$matches);foreach($matches[1] as $name)if(!in_array($name,$variables,true))throw new InvalidArgumentException('不支持的变量：'.$name);}
        $pdo->beginTransaction();$pdo->prepare('INSERT INTO postmark_settings(id,mail_enabled,bilingual) VALUES(1,?,?) ON DUPLICATE KEY UPDATE mail_enabled=VALUES(mail_enabled),bilingual=VALUES(bilingual)')->execute([(int)$input['enabled'],(int)$input['bilingual']]);$input=site_mail_templates($input);foreach(['zh','en','ja','fr','ru'] as $lang)$pdo->prepare('INSERT INTO postmark_mail_templates(record_kind,language,subject,body) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE subject=VALUES(subject),body=VALUES(body)')->execute([$kind,$lang,$input['subject_'.$lang],$input['body_'.$lang]]);$pdo->commit();
    }elseif($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'不支持的请求方法。'],405);
    json_response(['data'=>['kind'=>$kind,'settings'=>postmark_mail_settings($pdo,$kind),'defaults'=>postmark_mail_defaults($kind),'mail_ready'=>!empty(app_config()['mail']['enabled']),'from_address'=>app_config()['mail']['from_address']??'']]);
}catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();json_response(['error'=>$e instanceof InvalidArgumentException?$e->getMessage():'模板操作失败。'],422);}
