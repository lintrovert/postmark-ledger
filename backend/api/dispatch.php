<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/dispatch-query.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有分类与寄出权限。'],403);
    $pdo=db();$method=$_SERVER['REQUEST_METHOD'];
    if($method==='GET')json_response(['data'=>dispatch_query($pdo,$_GET)]);
    if($method==='POST'){
        $input=read_json();
        $data=($input['action']??'')==='pack_all'?dispatch_pack_all($pdo,$input):dispatch_create($pdo,$input);
        json_response(['data'=>$data],201);
    }
    if($method!=='PUT')json_response(['error'=>'不支持的请求方法。'],405);
    $id=filter_var($_GET['id']??null,FILTER_VALIDATE_INT);if(!$id||$id<1)throw new InvalidArgumentException('请选择寄回批次。');
    dispatch_update($pdo,$id,read_json());json_response(['data'=>['updated'=>true]]);
}catch(Throwable $e){
    if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();
    if($e instanceof PostmarkConflict)json_response(['error'=>$e->getMessage()],409);
    if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);
    error_log('Dispatch operation failed: '.get_class($e));json_response(['error'=>'分类与寄出操作暂不可用，请刷新后核对。'],503);
}
