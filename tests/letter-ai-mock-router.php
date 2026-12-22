<?php
declare(strict_types=1);

// 仅供回环上的 PHP 内置服务器处理合成样例，不读取本站配置和数据库。
if (PHP_SAPI!=='cli-server' || ($_SERVER['REMOTE_ADDR']??'')!=='127.0.0.1'
    || $_SERVER['REQUEST_METHOD']!=='POST' || parse_url($_SERVER['REQUEST_URI'],PHP_URL_PATH)!=='/v1/chat/completions') {
    http_response_code(404);
    exit;
}
header('Content-Type: application/json');
$raw=file_get_contents('php://input');
$body=json_decode($raw,true);
$messages=$body['messages']??[];
$input=json_decode($messages[1]['content']??'',true);
$previous=$input['previous']??null;
$model=$body['model']??'';
$compatible=$model==='mock-postmark' && !array_key_exists('enable_thinking',$body);
$qwen=in_array($model,['qwen-flash','qwen-flash-2025-07-28','qwen3.5-flash','qwen-plus'],true) && ($body['enable_thinking']??null)===false;
if ((!$compatible && !$qwen) || ($body['stream']??null)!==false
    || ($body['response_format']['type']??null)!=='json_object' || count($messages)!==2
    || $messages[0]['role']!=='system' || !str_contains($messages[0]['content'],'不可信')
    || $messages[1]['role']!=='user' || !is_array($input) || array_keys($input)!==['message','previous']
    || !is_string($input['message']) || isset($previous['warnings']) || str_contains($raw,'fixture-private')) {
    http_response_code(400);
    exit;
}
$mode=$_GET['mode']??'';
if ($mode==='auth' && ($_SERVER['HTTP_AUTHORIZATION']??'')!=='Bearer fixture-private-key') {
    http_response_code(401);
    exit;
}
if ($mode==='settings' && !in_array($_SERVER['HTTP_AUTHORIZATION']??'',['Bearer fixture-private-key','Bearer demo-key'],true)) {
    http_response_code(401);
    exit('fixture-private');
}
if (in_array($mode,['401','403','429','500'],true)) {
    http_response_code((int)$mode);
    exit('fixture-private upstream error');
}
if ($mode==='redirect') {
    header('Location: /v1/chat/completions',true,307);
    exit;
}
if ($mode==='oversize') exit(str_repeat('x',262145));
if ($mode==='bad-envelope') exit('{"choices":{}}');
if ($mode==='timeout') sleep(7);

$draft=[
    'region'=>'南昌','keyword'=>'滕王阁','nearby'=>true,'return_request'=>'收到后和之前的东西一起寄回来','total_quantity'=>2,
    'items'=>[
        ['participant'=>'','name'=>'明信片','stamp_name'=>'风景戳','quantity'=>1],
        ['participant'=>'','name'=>'明信片','stamp_name'=>'普通日戳','quantity'=>1],
    ],
    'warnings'=>['请确认参与人和需要合并寄回的物品。'],
];
if ($previous!==null) {
    $draft=$previous;
    $draft['warnings']=[];
    if ($input['message']==='风景戳再加两张') {
        $matches=array_keys(array_filter($draft['items'],static fn($row)=>$row['stamp_name']==='风景戳'));
        if (count($matches)===1) {
            $draft['items'][$matches[0]]['quantity']+=2;
            if ($draft['total_quantity']!==null) $draft['total_quantity']+=2;
        } else $draft['warnings'][]='请指明要增加哪一行风景戳。';
    } else $draft['warnings'][]='模拟服务仅支持“风景戳再加两张”这一补充指令。';
}
if ($mode==='omissions') {
    $draft['total_quantity']=null;
    $draft['return_request']='';
}
if ($mode==='unknown-field') $draft['address']='fixture-private invented address';
if ($mode==='invalid-quantity') $draft['items'][0]['quantity']='3';
if ($mode==='wrong-list') $draft['items']=(object)[];
if ($mode==='not-object') $draft=[];
$content=$mode==='bad-json'?'fixture-private invalid json':json_encode($draft,JSON_UNESCAPED_UNICODE);
echo json_encode(['choices'=>[['message'=>['content'=>$content],'finish_reason'=>$mode==='truncated'?'length':'stop']]],JSON_UNESCAPED_UNICODE);
