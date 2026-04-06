<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有打印权限。'],403);
    if($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'仅支持读取。'],405);
    $id=filter_var($_GET['batch_id']??null,FILTER_VALIDATE_INT);if(!$id||$id<1)throw new InvalidArgumentException('请选择寄回总包。');
    $s=db()->prepare('SELECT * FROM postmark_dispatch_batches WHERE id=?');$s->execute([$id]);$batch=$s->fetch();if(!$batch)throw new InvalidArgumentException('寄回总包不存在。');
    $card=['id'=>$id,'record_kind'=>'return','return_batch'=>true,'record_no'=>$batch['batch_no'],'call_sign'=>$batch['display_name'],'institution_name'=>$batch['display_name'],'address'=>$batch['return_address'],'public_token'=>$batch['public_token'],'notification_email'=>'','notification_status'=>'none','sent_date'=>$batch['sent_date'],'status'=>$batch['status']==='sent'?'sent':'pending','created_at'=>$batch['created_at']];
    if(!empty($GLOBALS['platform_tenant']['id']))$card['tenant_id']=$GLOBALS['platform_tenant']['id'];
    json_response(['data'=>['cards'=>[$card],'mail_enabled'=>false,'sync_error'=>'寄回总包标签：打印不登记实际寄出，不发送邮件。']]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){json_response(['error'=>'寄回标签暂不可用。'],503);}
