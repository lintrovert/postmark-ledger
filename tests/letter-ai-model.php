<?php
declare(strict_types=1);
if (PHP_SAPI!=='cli') exit;
require_once __DIR__.'/../backend/lib/letter-ai-model.php';

$count=0;
$check=static function(bool $ok,string $label) use (&$count): void {
    if (!$ok) throw new RuntimeException($label);
    ++$count;
};
$reject=static function(callable $action,string $errorClass,string $fragment) use ($check): void {
    try { $action(); }
    catch (Throwable $error) {
        $check($error instanceof $errorClass && str_contains($error->getMessage(),$fragment)
            && !str_contains($error->getMessage(),'fixture-private'), '错误处理异常：'.$fragment);
        return;
    }
    throw new RuntimeException('未拒绝：'.$fragment);
};

// 不使用真实环境配置，所有 HTTP 请求都发往本脚本创建的回环服务。
foreach (['ENABLED','URL','MODEL','KEY','TIMEOUT'] as $name) putenv('POSTMARK_AI_'.$name);
$defaults=letter_ai_config();
$message='帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，收到后和之前的东西一起寄回来';
$check($defaults===['enabled'=>false,'model'=>'qwen-flash','url'=>'https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions',
    'key'=>'','timeout'=>25],'百炼默认配置有误');
$reject(fn()=>letter_ai_extract($defaults,$message,null),LetterAiModelError::class,'尚未启用');
$reject(fn()=>letter_ai_extract($defaults,'  ',null),InvalidArgumentException::class,'4000');
$reject(fn()=>letter_ai_extract($defaults,str_repeat('戳',4001),null),InvalidArgumentException::class,'4000');
$enabled=['enabled'=>true]+$defaults;
$reject(fn()=>letter_ai_extract($enabled,$message,null),LetterAiModelError::class,'密钥');
foreach (['http://example.invalid/','http://127.0.0.1.example.invalid/','http://localhost@example.invalid/','file:///tmp/','https://user@example.invalid/'] as $url)
    $reject(fn()=>letter_ai_extract(['url'=>$url]+$enabled,$message,null),LetterAiModelError::class,'HTTPS');
$reject(fn()=>letter_ai_extract(['key'=>"fixture-private\r\nOther: 1"]+$enabled,$message,null),LetterAiModelError::class,'密钥');
$reject(fn()=>letter_ai_extract(['timeout'=>61,'key'=>'fixture-private']+$enabled,$message,null),LetterAiModelError::class,'超时配置');

$listener=stream_socket_server('tcp://127.0.0.1:0');
if (!$listener) throw new RuntimeException('没有可用回环端口。');
$address=stream_socket_get_name($listener,false);
fclose($listener);
$url='http://'.$address.'/v1/chat/completions';
$sink=['file',PHP_OS_FAMILY==='Windows'?'NUL':'/dev/null','a'];
$server=proc_open([PHP_BINARY,'-S',$address,__DIR__.'/letter-ai-mock-router.php'],[['pipe','r'],$sink,$sink],$pipes,__DIR__);
if (!is_resource($server)) throw new RuntimeException('无法启动模拟模型。');
fclose($pipes[0]);
try {
    for ($i=0;$i<100;$i++) {
        $ready=@stream_socket_client('tcp://'.$address,$errno,$reason,0.15);
        if ($ready) { fclose($ready); break; }
        usleep(30000);
    }
    if (!$ready || !proc_get_status($server)['running']) throw new RuntimeException('模拟模型未就绪。');

    putenv('POSTMARK_AI_ENABLED=1');
    putenv('POSTMARK_AI_URL='.$url);
    putenv('POSTMARK_AI_TIMEOUT=5');
    $qwen=letter_ai_config();
    $check($qwen['url']===$url && $qwen['timeout']===5,'本机模型配置未生效');
    $draft=letter_ai_extract($qwen,$message,null);
    $check($draft['nearby'] && $draft['region']==='南昌' && $draft['keyword']==='滕王阁'
        && $draft['return_request']==='收到后和之前的东西一起寄回来' && $draft['total_quantity']===2
        && array_column($draft['items'],'stamp_name')===['风景戳','普通日戳'],'千问模拟提取失败');
    $check(letter_ai_extract(['model'=>'qwen-flash-2025-07-28']+$qwen,$message,null)===$draft,'快照版参数有误');
    $omit=['url'=>$url.'?mode=omissions']+$qwen;
    $repair=letter_ai_extract($omit,'帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，先别合并寄回。',null);
    $check($repair['total_quantity']===2 && $repair['return_request']==='先别合并寄回','模型漏填时应从原话核对总数和否定要求');
    $increase=letter_ai_extract($omit,'风景戳再加两张',$repair);
    $check($increase['total_quantity']===4 && $increase['return_request']==='先别合并寄回','补充保留否定寄回及核对增量');
    $mixed=letter_ai_reconcile(['region'=>'南昌上海路','keyword'=>'上海路邮政支局',
        'warnings'=>['明细数量与总数不一致，总数应为4，需确认是否所有物品均需寄回','请核实同名参与人。']]+$increase,'风景戳再加两张',$repair);
    $check($mixed['region']==='南昌' && $mixed['keyword']==='上海路邮政支局','纠正模型把路名重复放入城市字段');
    $check($mixed['warnings']===['需确认是否所有物品均需寄回','请核实同名参与人。'],'合计正确时滤掉相互矛盾的算术提示，保留人工核对事项');
    $check(letter_ai_explicit_total('请帮我寄１２张明信片去南昌。')===12,'全角数量');
    $check(letter_ai_explicit_total('帮我寄两张明信片到南昌，一张日戳、一张风景戳。')===2,'顿号分隔的明细不属于追加');
    foreach (['一'=>1,'两'=>2,'十'=>10,'十二'=>12,'二十一'=>21,'一百零二'=>102,'两百三十六'=>236,'一千'=>1000] as $word=>$number) {
        $check(letter_ai_explicit_total('这次总共'.$word.'件')===$number,'汉字数量 '.$word);
    }
    foreach (['两三张','一百二张','一千零一件','0件','1001枚'] as $invalid) {
        $check(letter_ai_explicit_total('共'.$invalid)===null,'不猜测非法或不明确的数量');
    }
    foreach (['小甲两张，小乙一张','寄两张明信片和三枚邮票','每人共两张','风景戳再加两张','帮我寄一张明信片，另加两张风景戳'] as $line) {
        $check(letter_ai_explicit_total($line)===null,'不把个人需求或追加量当总数');
    }
    $conflict=letter_ai_reconcile($draft,'总共三张明信片，甲乙各一张。先别合并寄回。',null);
    $check($conflict['total_quantity']===3 && array_sum(array_column($conflict['items'],'quantity'))===2
        && $conflict['return_request']==='先别合并寄回','保留真实冲突，纠正相反方向的寄回要求');
    foreach (['收到后分别寄回给两人','分别寄回','别忘了合并寄回','不要风景戳，合并寄回','这两封区别寄回方式'] as $positive) {
        $check(letter_ai_negative_clauses($positive)==='','没有否定寄回要求时不可新增限制');
    }
    foreach (['先别合并寄回','不要和上次的一起寄回来','暂时不要寄回','先别寄回，等我通知','不用合寄','别和之前一起寄','请不要合并，分开寄回'] as $negative) {
        $check(letter_ai_negative_clauses('明信片，'.$negative.'。')===$negative,'保留否定指令 '.$negative);
    }

    putenv('POSTMARK_AI_MODEL=mock-postmark');
    putenv('POSTMARK_AI_KEY=fixture-private-key');
    $config=letter_ai_config();
    foreach (['手机 +86 138-0000-0000','１３８ ００００ ００００','邮箱 demo+alpha@example.invalid','邮箱 abc＠example．invalid',
        '身份证 990000 20000101 000X','证件 990000000000000','寄回地址：合成测试小区 1 栋','收件人地址测试市样例街 3 号','家庭住址是样例路'] as $private)
        $reject(fn()=>letter_ai_extract($config,$private,null),InvalidArgumentException::class,'替换后重试');
    $check(letter_ai_extract($config,'滕王阁附近，邮局收件地址：测试市样例街 1 号，回邮地址待定',null)===$draft,'拦截了邮局地址或普通地标');
    $privateDraft=$draft;
    $privateDraft['items'][0]['participant']='demo@example.invalid';
    $reject(fn()=>letter_ai_extract($config,'再加两张',$privateDraft),InvalidArgumentException::class,'替换后重试');
    $reject(fn()=>letter_ai_extract($config,'再加两张',['return_request'=>'回邮地址：测试市示例路']+$draft),InvalidArgumentException::class,'替换后重试');
    $draft['items'][0]['participant']='小甲';
    $draft['warnings']=['fixture-private：仅本地可见 demo@example.invalid'];
    $updated=letter_ai_extract(['url'=>$url.'?mode=auth']+$config,'风景戳再加两张',$draft);
    $check($updated['total_quantity']===4 && $updated['items'][0]['participant']==='小甲'
        && array_column($updated['items'],'quantity')===[3,1],'未保留手改内容或增量错误');
    $draft['items'][1]['stamp_name']='风景戳';
    $ambiguous=letter_ai_extract($config,'风景戳再加两张',$draft);
    $check($ambiguous['items']===$draft['items'] && $ambiguous['warnings']!==[],'重名歧义未保留');
    $incomplete=$draft;
    $incomplete['total_quantity']=null;
    $incomplete['items'][0]['quantity']=null;
    $check(letter_ai_validate_draft($incomplete)===$incomplete,'未填写数量的草稿不能继续编辑');

    foreach (['bad-json'=>'格式','bad-envelope'=>'完整','not-object'=>'格式','wrong-list'=>'格式','truncated'=>'完整',
        'unknown-field'=>'格式','invalid-quantity'=>'格式','oversize'=>'失败','redirect'=>'失败',
        '401'=>'认证','403'=>'认证','429'=>'额度','500'=>'失败'] as $mode=>$fragment) {
        $reject(fn()=>letter_ai_extract(['url'=>$url.'?mode='.$mode]+$config,$message,null),LetterAiModelError::class,$fragment);
    }
    foreach ([
        [['address'=>'fixture-private'],'格式'],
        [['nearby'=>1],'格式'],
        [['region'=>str_repeat('城',81)],'过长'],
        [['keyword'=>"混合\n关键词"],'无效'],
        [['warnings'=>array_fill(0,21,'待核对')],'格式'],
        [['items'=>array_fill(0,51,$draft['items'][0])],'50 行'],
        [['items'=>[['email'=>'fixture-private']+$draft['items'][0]]],'格式'],
        [['items'=>[['quantity'=>0]+$draft['items'][0]]],'整数'],
        [['total_quantity'=>1001],'整数'],
    ] as [$override,$fragment]) {
        $reject(fn()=>letter_ai_extract($config,'补充',$override+$draft),InvalidArgumentException::class,$fragment);
    }
    $reject(fn()=>letter_ai_extract(['url'=>$url.'?mode=timeout']+$config,$message,null),LetterAiModelError::class,'超时');
    echo "建单助手模型客户端通过 $count 项检查（本地模拟 HTTP）。\n";
} finally {
    proc_terminate($server);
    proc_close($server);
}
