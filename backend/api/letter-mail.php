<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require __DIR__.'/../lib/postmark-mail.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_mode()||!postmark_permissions()['notifications'])json_response(['error'=>'没有邮件权限。'],403);
    $pdo=db();$settings=postmark_mail_settings($pdo);$enabled=$settings['enabled']&&!empty(app_config()['mail']['enabled']);
    if($_SERVER['REQUEST_METHOD']==='GET'){
        $raw=$_GET['letter_ids']??'';if(!is_string($raw)||!preg_match('/^[1-9][0-9]*(?:,[1-9][0-9]*)*$/D',$raw)||strlen($raw)>2100)throw new InvalidArgumentException('编号格式无效。');$ids=array_unique(explode(',',$raw));if(count($ids)>100)throw new InvalidArgumentException('最多 100 封。');
        $s=$pdo->prepare("SELECT l.id,l.notification_email,n.status,n.attempts,n.last_error,n.sent_at,n.attempted_at,(n.status='sending' AND n.attempted_at<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 5 MINUTE)) AS stale FROM postmark_letters l LEFT JOIN postmark_notifications n ON n.letter_id=l.id WHERE l.record_kind='postcard' AND l.id IN (".implode(',',array_fill(0,count($ids),'?')).')');$s->execute(array_values($ids));$rows=[];
        foreach($s->fetchAll() as $row){$row['status']=$row['status']??($row['notification_email']!==''?'draft':'none');unset($row['notification_email']);$row['id']=(int)$row['id'];$row['stale']=(bool)$row['stale'];$row['can_send']=$enabled&&in_array($row['status'],['draft','pending'],true);$row['can_retry']=$enabled&&(in_array($row['status'],['failed','unknown'],true)||$row['stale']);$rows[]=$row;}json_response(['data'=>['rows'=>$rows,'enabled'=>$enabled]]);
    }
    if($_SERVER['REQUEST_METHOD']!=='POST')json_response(['error'=>'不支持的请求方法。'],405);
    if(!$enabled)throw new InvalidArgumentException('本地邮件未配置或寄信通知未启用。');
    $input=read_json();$action=$input['action']??'';
    if($action==='print'){$ids=$input['letter_ids']??[];if(!is_array($ids)||!$ids||count($ids)>100)throw new InvalidArgumentException('每批最多 100 封。');foreach($ids as $id)if(!is_int($id)||$id<1)throw new InvalidArgumentException('编号无效。');$rows=[];foreach(array_unique($ids) as $id){postmark_mail_schedule($pdo,$id);$s=$pdo->prepare('SELECT status FROM postmark_notifications WHERE letter_id=?');$s->execute([$id]);$rows[]=['id'=>$id,'status'=>$s->fetchColumn()?:'none'];}json_response(['data'=>$rows]);}
    $id=filter_var($input['letter_id']??null,FILTER_VALIDATE_INT);if(!$id||$id<1)throw new InvalidArgumentException('请选择明信片。');if(postmark_get($pdo,$id)['record_kind']!=='postcard')throw new InvalidArgumentException('求戳信不向收件机构发信。');
    if($action==='send')postmark_mail_schedule($pdo,$id);
    elseif($action==='retry'){$pdo->beginTransaction();$s=$pdo->prepare('SELECT *,attempted_at<DATE_SUB(UTC_TIMESTAMP(),INTERVAL 5 MINUTE) AS stale FROM postmark_notifications WHERE letter_id=? FOR UPDATE');$s->execute([$id]);$row=$s->fetch();if(!$row||!in_array($row['status'],['failed','unknown','sending'],true)||($row['status']==='sending'&&!$row['stale']))throw new PostmarkConflict('此通知不能重试。');if(in_array($row['status'],['unknown','sending'],true)&&($input['confirm_unknown']??false)!==true)throw new PostmarkConflict('请先核查是否已收到邮件，明确确认后再重试。');$pdo->prepare("UPDATE postmark_notifications SET status='pending' WHERE letter_id=?")->execute([$id]);$pdo->commit();}
    elseif($action!=='dispatch')throw new InvalidArgumentException('操作无效。');
    postmark_mail_dispatch($pdo,$id);$s=$pdo->prepare('SELECT status,last_error,sent_at FROM postmark_notifications WHERE letter_id=?');$s->execute([$id]);json_response(['data'=>$s->fetch()?:['status'=>'none','last_error'=>'','sent_at'=>null]]);
}catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();if($e instanceof PostmarkConflict)json_response(['error'=>$e->getMessage()],409);if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);json_response(['error'=>'寄信通知暂不可用。'],503);}
