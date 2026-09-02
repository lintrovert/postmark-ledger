<?php
declare(strict_types=1);
// The only public PHP entry point. Application code and keys stay outside public/.
$project=dirname(__DIR__);
require_once $project.'/backend/lib/http-security.php';
qsl_security_headers();
require_once $project.'/backend/lib/postmark-mode.php';
postmark_request_guard();
$path=parse_url($_SERVER['REQUEST_URI']??'/',PHP_URL_PATH);
if(!is_string($path)){$path='';}
$path=rawurldecode($path);
$notFound=static function(): never {http_response_code(404);header('Content-Type: text/plain; charset=utf-8');exit('Not found');};
if(str_contains($path,"\0")||str_contains($path,'\\')||preg_match('~(?:^|/)\.{1,2}(?:/|$)~',$path))$notFound();
if($path==='/'){
    require_once $project.'/backend/lib/key-integrity.php';qsl_guard_startup($project);
    header('Location: '.(is_file($project.'/backend/config.php')?'/letters':'/install'),true,302);exit;
}
$pages=['letters'=>'index','postcards'=>'postcards','shipments'=>'shipments','received'=>'received','account'=>'account','notifications'=>'notifications','platform'=>'platform','dispatch'=>'dispatch','my-pool'=>'my-pool','parcel'=>'parcel','return-parcel'=>'return-parcel','confirm'=>'confirm','recover'=>'recover','login'=>'login','register'=>'register','verify-email'=>'verify-email','password-reset'=>'password-reset'];
$pages['stamp-map']='stamp-atlas';
$pages['stamp-atlas']='stamp-atlas';
$pages['address-book']='address-book';
$pages['workdesk']='workdesk';
if(isset($pages[substr($path,1)])){
    if(!in_array($_SERVER['REQUEST_METHOD'],['GET','HEAD'],true)){http_response_code(405);header('Allow: GET, HEAD');exit;}
    header('Content-Type: text/html; charset=utf-8');if($_SERVER['REQUEST_METHOD']!=='HEAD')readfile($project.'/frontend/'.$pages[substr($path,1)].'.html');exit;
}
if($path==='/install'){if(getenv('POSTMARK_SITE_HOST'))$notFound();$file=$project.'/install.php';}
elseif(preg_match('~^/api/([a-z][a-z0-9-]*)$~D',$path,$match)){$file=$project.'/backend/api/'.$match[1].'.php';if(!is_file($file))$notFound();}
elseif(preg_match('~^/assets/((?:[A-Za-z0-9_-]+/)*[A-Za-z0-9][A-Za-z0-9_.-]*\.(js|css|svg|png|jpg|jpeg|webp|gif|ico|woff|woff2|ttf))$~D',$path,$match)){
    $file=realpath($project.'/frontend/'.$match[1]);$root=realpath($project.'/frontend').DIRECTORY_SEPARATOR;
    if(!$file||!is_file($file)||strncmp($file,$root,strlen($root))!==0)$notFound();
    if(!in_array($_SERVER['REQUEST_METHOD'],['GET','HEAD'],true)){http_response_code(405);header('Allow: GET, HEAD');exit;}
    $types=['js'=>'text/javascript','css'=>'text/css','svg'=>'image/svg+xml','png'=>'image/png','jpg'=>'image/jpeg','jpeg'=>'image/jpeg','webp'=>'image/webp','gif'=>'image/gif','ico'=>'image/x-icon','woff'=>'font/woff','woff2'=>'font/woff2','ttf'=>'font/ttf'];
    header('Content-Type: '.$types[$match[2]]);header('Content-Length: '.filesize($file));if($_SERVER['REQUEST_METHOD']!=='HEAD')readfile($file);exit;
}else{$notFound();}
$_SERVER['SCRIPT_NAME']=$path;$_SERVER['PHP_SELF']=$path;$_SERVER['SCRIPT_FILENAME']=$file;unset($_SERVER['PATH_INFO']);
require $file;
