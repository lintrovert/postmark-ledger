<?php
declare(strict_types=1);
define('QSL_RECOVERY_CONTEXT',true);
$recoveryStarted=microtime(true);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/password-recovery.php';
require_once __DIR__.'/../lib/recovery-dispatch.php';
handle_cors();header('Cache-Control: no-store');
function recovery_response(array $data,int $status=200): void {
    $delivery='manual';
    if(!empty($GLOBALS['recovery_dispatch_requested']))$delivery=recovery_dispatch_start();
    if($delivery==='unavailable'){
        error_log('Recovery automatic delivery unavailable: enable PHP CLI/proc_open or PHP-FPM');
        if(empty($data['data']['reauthenticate'])){$status=503;$data=['error'=>'服务器未开放自动后台发信，请联系管理员检查 PHP 运行方式。'];}
        else $data['data']['delivery_warning']='密码已重置，但变更通知暂时无法自动发送。';
    }
    $remaining=300000-(int)((microtime(true)-$GLOBALS['recoveryStarted'])*1000000);
    if($remaining>0)usleep($remaining);
    if($delivery==='fpm'){
        ignore_user_abort(true);http_response_code($status);echo json_encode($data,JSON_UNESCAPED_UNICODE|JSON_UNESCAPED_SLASHES);
        if(fastcgi_finish_request())try{recovery_auto_drain();}catch(Throwable $error){error_log('Recovery post-response delivery failed: '.get_class($error));}
        exit;
    }
    json_response($data,$status);
}
if($_SERVER['REQUEST_METHOD']!=='POST')recovery_response(['error'=>'仅支持 POST。'],405);
try {
    $input=read_json();$action=$input['action']??'';$identifier=$input['identifier']??$input['username']??$input['email']??null;
    $email=array_key_exists('identifier',$input)?null:($input['email']??null);
    if(!in_array($action,['request','confirm'],true))throw new InvalidArgumentException('不支持的密码找回操作。');
    if(!is_string($identifier)||trim($identifier)===''||strlen($identifier)>254||preg_match('/[\x00-\x1F\x7F]/',$identifier))throw new InvalidArgumentException('请填写账号或已验证邮箱。');
    $identifier=trim($identifier);
    if(str_contains($identifier,'@')?!filter_var($identifier,FILTER_VALIDATE_EMAIL):strlen($identifier)>64)throw new InvalidArgumentException('账号或邮箱格式不正确。');
    if($email!==null){if(!is_string($email)||strlen($email)>254||!filter_var(trim($email),FILTER_VALIDATE_EMAIL))throw new InvalidArgumentException('请填写有效邮箱。');$email=trim($email);}
    if($action==='confirm'){
        $code=$input['code']??null;$password=$input['new_password']??null;$confirmation=$input['new_password_confirm']??null;
        if(!is_string($code)||strlen($code)>128)throw new InvalidArgumentException('请填写邮件中的重置码。');
        $code=strtoupper(preg_replace('/[\s-]+/','',$code));
        if(!preg_match('/^[A-F0-9]{32}$/D',$code))throw new InvalidArgumentException('重置码应为邮件中的 32 位字母和数字。');
        if(!qsl_password_valid($password))throw new InvalidArgumentException(QSL_PASSWORD_RULE);
        if(!is_string($confirmation)||!hash_equals($password,$confirmation))throw new InvalidArgumentException('两次新密码不一致。');
    }
    $pdo=platform_db();$retry=recovery_client_limit($pdo);
    if($retry){header('Retry-After: '.$retry);recovery_response(['error'=>'找回请求过于频繁，请稍后再试。'],429);}
    $GLOBALS['recovery_dispatch_requested']=true;
    if($action==='request'){
        try {recovery_request($pdo,$identifier,$email);}
        catch(Throwable $error){if($pdo->inTransaction())$pdo->rollBack();error_log('Recovery request failed: '.get_class($error));}
        recovery_response(['data'=>['message'=>'如所填账号或邮箱符合找回条件，重置邮件将发送至已验证邮箱，请稍后查收。']]);
    }
    if(!recovery_confirm($pdo,$identifier,$email,$code,$password))recovery_response(['error'=>'账号或邮箱、重置码无效，或重置码已过期、已使用。'],422);
    recovery_response(['data'=>['reauthenticate'=>true,'message'=>'密码已重置，所有旧会话已退出，请使用新密码登录。']]);
} catch(InvalidArgumentException $error){
    if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();recovery_response(['error'=>$error->getMessage()],422);
} catch(Throwable $error){
    if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();error_log('Recovery operation failed: '.get_class($error));recovery_response(['error'=>'密码找回服务暂不可用，请稍后重试。'],503);
}
