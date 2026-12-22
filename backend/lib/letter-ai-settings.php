<?php
declare(strict_types=1);
require_once __DIR__.'/letter-ai-model.php';
require_once __DIR__.'/secure-config.php';

const LETTER_AI_SETTINGS_FILE = '/backend/tenant-config/letter-ai.php';
const LETTER_AI_MODELS = ['qwen-flash','qwen3.5-flash','qwen-plus'];

final class LetterAiSettingsConflict extends RuntimeException {}

// 模型地址仅取自服务端。更换地址后，不把旧密钥转交给新的服务。
function letter_ai_settings(): array {
    $env = letter_ai_config();
    $endpoint = letter_ai_endpoint($env['url']);
    $path = dirname(__DIR__,2).LETTER_AI_SETTINGS_FILE;
    if (is_link($path)) throw new RuntimeException('配置路径无效。');
    $saved = is_file($path) ? require $path : null;
    $target = hash('sha256',$env['url']);
    $models = array_values(array_unique([...LETTER_AI_MODELS,$env['model']]));
    $config = $env + [
        'models'=>$models, 'host'=>$endpoint['host'], 'local'=>$endpoint['local'],
        'mock'=>$endpoint['local'] && $env['model']==='mock-postmark',
        'key_source'=>$env['key']==='' ? 'none' : 'environment',
        'target'=>$target, 'changed'=>false
    ];
    if ($saved!==null) {
        if (!is_array($saved) || !is_bool($saved['enabled']??null) || !is_string($saved['key']??null)
            || !is_string($saved['revision']??null) || !is_string($saved['target']??null)) {
            throw new RuntimeException('模型配置无效。');
        }
        $config['changed'] = $saved['target']!==$target || !in_array($saved['model']??null,$models,true);
        $config['enabled'] = !$config['changed'] && $saved['enabled'];
        if (!$config['changed']) {
            $config['model'] = $saved['model'];
            if ($saved['key']!=='') {
                $config['key'] = $saved['key'];
                $config['key_source'] = 'stored';
            }
        }
    }
    $config['revision'] = hash('sha256',$target.':'.($saved['revision']??''));
    return $config;
}

function letter_ai_settings_view(#[SensitiveParameter] array $config): array {
    return array_intersect_key($config,array_flip([
        'enabled','model','models','host','local','mock','key_source','changed','revision'
    ]));
}

function letter_ai_settings_input(#[SensitiveParameter] array $input, bool $testing): array {
    $config = letter_ai_settings();
    if (($input['revision']??null)!==$config['revision']) {
        throw new LetterAiSettingsConflict('模型配置已更改，请重新读取后再操作。');
    }
    $key = $input['key']??'';
    $clear = $input['clear_key']??false;
    if (array_diff(array_keys($input),['enabled','model','key','clear_key','revision'])
        || !in_array($input['model']??null,$config['models'],true)
        || !is_bool($input['enabled']??null) || !is_bool($clear)) {
        throw new InvalidArgumentException('请选择有效的模型和启用状态。');
    }
    if (!is_string($key) || !preg_match('/^[!-~]{0,512}$/D',$key)) {
        throw new InvalidArgumentException('API Key 格式无效，请检查空格、换行和长度。');
    }
    if ($clear && ($testing || $key!=='' || $input['enabled'] || $config['key_source']!=='stored')) {
        throw new InvalidArgumentException('清除密钥时请同时停用助手。');
    }
    if ($clear) {
        $config['key'] = '';
    } elseif ($key!=='') {
        $config['key'] = $key;
        $config['key_source'] = 'stored';
    }
    $config['enabled'] = $testing || $input['enabled'];
    $config['model'] = $input['model'];
    if ($config['enabled']) {
        if (!$config['local'] && $config['key']==='') throw new InvalidArgumentException('请先填写 API Key。');
        letter_ai_validate_connection($config);
    }
    return $config;
}

function letter_ai_save_settings(#[SensitiveParameter] array $input): array {
    $root = dirname(__DIR__,2);
    $path = $root.LETTER_AI_SETTINGS_FILE;
    $lock = @fopen($root.'/backend/.letter-ai.lock','c');
    if (!$lock) throw new RuntimeException('模型配置目录不可写。');
    try {
        if (!flock($lock,LOCK_EX)) throw new RuntimeException('配置锁不可用。');
        $config = letter_ai_settings_input($input,false);
        $saved = [
            'enabled'=>$config['enabled'], 'model'=>$config['model'],
            // 服务器环境变量由部署者维护，留空沿用时不复制到站点文件。
            'key'=>$config['key_source']==='stored' ? $config['key'] : '',
            'target'=>$config['target'], 'revision'=>bin2hex(random_bytes(16))
        ];
        migration_atomic_write($path,migration_config_code($path,$root,$saved));
        clearstatcache(true,$path);
        return letter_ai_settings_view(letter_ai_settings());
    } finally {
        fclose($lock);
    }
}

function letter_ai_test_connection(#[SensitiveParameter] array $input): array {
    $config = letter_ai_settings_input($input,true);
    $start = hrtime(true);
    $draft = letter_ai_extract($config,'帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳。',null);
    if (!$draft['items']) throw new LetterAiModelError('模型已响应，但未能从示例中提取物品。请检查模型选择。');
    return ['model'=>$config['model'],'elapsed_ms'=>(int)round((hrtime(true)-$start)/1000000)];
}
