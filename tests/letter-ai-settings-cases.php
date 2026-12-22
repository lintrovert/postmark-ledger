<?php
declare(strict_types=1);

// 只从隔离站点加载配置读写函数。
function verify_ai_settings(string $root, string $token, array $message): void {
    require_once "$root/backend/lib/letter-ai-settings.php";
    require_once "$root/backend/lib/backup.php";
    $path = $root.LETTER_AI_SETTINGS_FILE;
    $endpoint = 'letter-ai-settings';
    request_api($endpoint,'',null,401);
    $original = request_api($endpoint,$token)['data'];
    verify($original['mock'] && $original['key_source']==='environment' && $original['model']==='mock-postmark'
        && in_array('qwen3.5-flash',$original['models'],true),'初次读取应沿用环境变量。');
    $safe = static function(array $result): void {
        $text = json_encode($result,JSON_THROW_ON_ERROR);
        verify(!preg_match('/"key"|"url"|fixture-private|demo-key|mode=settings|滕王阁/',$text),'设置响应不得含原始密钥、端点参数或模型内容。');
    };
    $safe($original);
    $data = ['enabled'=>false,'model'=>'qwen-plus','key'=>'demo-key','revision'=>$original['revision']];
    $probe = request_api($endpoint,$token,$data)['data'];
    $safe($probe);
    verify($probe['model']==='qwen-plus' && is_int($probe['elapsed_ms']) && !is_file($path),'测试未保存模型时不可写入配置。');
    $safe(request_api($endpoint,$token,['key'=>'invalid-key']+$data,502));
    foreach ([['url'=>'http://localhost'],['message'=>'模拟私有数据'],['key'=>"invalid\nkey"],['key'=>str_repeat('A',513)],
              ['model'=>'unknown'],['enabled'=>'1'],['clear_key'=>true]] as $change) {
        request_api($endpoint,$token,$change+$data,422);
    }
    verify(!is_file($path),'错误或失败的测试不改变配置。');

    $update = ['enabled'=>true,'model'=>'qwen3.5-flash']+$data;
    $saved = request_api($endpoint,$token,$update,200,'PUT')['data'];
    $safe($saved);
    verify($saved['enabled'] && $saved['key_source']==='stored' && $saved['revision']!==$original['revision'],'保存新密钥和版本号。');
    verify(!str_contains(file_get_contents($path),'demo-key') && letter_ai_settings()['key']==='demo-key','密钥必须加密保存并可由站点解密。');
    $relative = ltrim(LETTER_AI_SETTINGS_FILE,'/');
    verify(backup_file_allowed($relative) && backup_config_envelope(file_get_contents($path),$relative)!=='','配置应兼容加密备份格式。');
    $info = request_api('letter-ai',$token)['data'];
    verify($info['model']==='qwen3.5-flash' && $info['can_manage'] && $info['mock'],'建单页应立即读取已保存的模型。');
    verify(request_api('letter-ai',$token,$message)['data']['draft']['total_quantity']===2,'建单接口应能用新配置调用模拟模型。');
    request_api($endpoint,$token,$data,409,'PUT');
    $reuse = ['key'=>'','revision'=>$saved['revision']]+$data;
    $off = request_api($endpoint,$token,$reuse,200,'PUT')['data'];
    verify(!$off['enabled'] && $off['model']==='qwen-plus' && letter_ai_settings()['key']==='demo-key','停用时留空应保留已有密钥。');
    request_api('letter-ai',$token,$message,503);
    $reuse['revision']=$off['revision'];
    $safe(request_api($endpoint,$token,$reuse));
    verify(request_api($endpoint,$token)['data']===$off,'测试保存过的密钥不应重新启用或更改设置。');

    $url = getenv('POSTMARK_AI_URL');
    putenv("POSTMARK_AI_URL=$url&changed=1");
    $changed = letter_ai_settings();
    verify($changed['changed'] && !$changed['enabled'] && $changed['key']!=='demo-key','服务地址更改后不可复用保存在站点中的密钥。');
    putenv("POSTMARK_AI_URL=$url");
    $clear = request_api($endpoint,$token,['clear_key'=>true]+$reuse,200,'PUT')['data'];
    verify(!$clear['enabled'] && $clear['key_source']==='environment' && letter_ai_settings()['key']!=='demo-key','移除已保存密钥后仍应停用助手。');
    $restore = ['model'=>'mock-postmark','enabled'=>true,'key'=>'','revision'=>$clear['revision']];
    $safe(request_api($endpoint,$token,$restore,200,'PUT'));
    putenv('POSTMARK_AI_KEY');
    putenv('POSTMARK_AI_URL');
    putenv('POSTMARK_AI_MODEL');
    $empty = letter_ai_settings();
    verify($empty['model']==='qwen-flash' && $empty['key_source']==='none' && !$empty['enabled'],'切换回北京默认配置时不得继续使用模拟密钥。');
    try {
        letter_ai_settings_input(['enabled'=>true,'model'=>'qwen-flash','key'=>'','revision'=>$empty['revision']],true);
        throw new RuntimeException('远程模型无密钥时应拒绝测试。');
    } catch (InvalidArgumentException $e) {verify(str_contains($e->getMessage(),'API Key'),'缺少密钥应提示填写。');}
    putenv("POSTMARK_AI_URL=$url");
    putenv('POSTMARK_AI_MODEL=mock-postmark');
    putenv('POSTMARK_AI_KEY=fixture-private-key');
}
