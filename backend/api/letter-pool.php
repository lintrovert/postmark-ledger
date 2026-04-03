<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有拼车管理权限。'],403);
    $id=filter_var($_GET['letter_id']??null,FILTER_VALIDATE_INT);if(!$id||$id<1)throw new InvalidArgumentException('请选择求戳信。');
    $pdo=db();$method=$_SERVER['REQUEST_METHOD'];
    if($method==='GET')json_response(['data'=>($_GET['preview']??'')==='1'?pool_preview($pdo,$id):pool_read($pdo,$id)]);
    $input=read_json();
    if($method==='PUT')json_response(['data'=>pool_save($pdo,$id,$input)]);
    if($method!=='POST')json_response(['error'=>'不支持的请求方法。'],405);
    if(!postmark_permissions()['notifications'])json_response(['error'=>'没有通知权限。'],403);
    if(($input['action']??'')==='queue')json_response(['data'=>pool_queue($pdo,$id,$input)]);
    if(!in_array($input['action']??'',['dispatch','retry'],true))throw new InvalidArgumentException('操作无效。');
    $memberId=$input['member_id']??null;if(!is_int($memberId)||$memberId<1)throw new InvalidArgumentException('请选择拼车用户。');
    json_response(['data'=>pool_dispatch($pdo,$id,$memberId,$input['action']==='retry',($input['confirm_unknown']??false)===true)]);
}catch(Throwable $e){
    if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();
    if($e instanceof PostmarkConflict)json_response(['error'=>$e->getMessage()],409);
    if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);
    error_log('Pool operation failed: '.get_class($e));json_response(['error'=>'拼车操作暂不可用，请重新读取核对状态；不会自动重发邮件。'],503);
}
