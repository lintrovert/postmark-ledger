<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有打印权限。'],403);
    if($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'仅支持读取。'],405);
    $id=filter_var($_GET['letter_id']??null,FILTER_VALIDATE_INT);if(!$id||$id<1)throw new InvalidArgumentException('请选择求戳信。');
    $data=pool_read(db(),$id);$cards=[];
    foreach($data['units'] as $unit){$card=postmark_print_shape($data['letter']);$card['id']=$unit['id'];$card['letter_id']=$id;$card['record_no']=$unit['code'];$card['letter_no']=$unit['code'];$card['public_token']=$unit['public_token'];$card['unit']=true;foreach($data['items'] as $item)if($item['id']===$unit['item_id'])$card['call_sign']=$item['stamp_name'].' / '.$item['name'];$cards[]=$card;}
    json_response(['data'=>['cards'=>$cards,'mail_enabled'=>false,'sync_error'=>'逐件标签：打印不登记寄出，不触发邮件。']]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){json_response(['error'=>'逐件打印数据暂不可用。'],503);}
