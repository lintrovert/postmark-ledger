<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/letter-ai-settings.php';
require_once __DIR__.'/../lib/rate-limit.php';

handle_cors();
header('Cache-Control: no-store');
platform_root_only();

try {
    switch ($_SERVER['REQUEST_METHOD']) {
        case 'GET':
            json_response(['data'=>letter_ai_settings_view(letter_ai_settings())]);
        case 'PUT':
            json_response(['data'=>letter_ai_save_settings(read_json())]);
        case 'POST':
            postmark_rate_limit(platform_db(),'letter-ai-test','POST');
            json_response(['data'=>letter_ai_test_connection(read_json())]);
        default:
            json_response(['error'=>'不支持的请求方法。'],405);
    }
} catch (LetterAiSettingsConflict $e) {
    json_response(['error'=>$e->getMessage()],409);
} catch (InvalidArgumentException $e) {
    json_response(['error'=>$e->getMessage()],422);
} catch (LetterAiModelError $e) {
    json_response(['error'=>$e->getMessage()],502);
} catch (Throwable $e) {
    error_log('Letter AI settings failure: '.get_class($e));
    json_response(['error'=>'模型设置暂不可用，请检查站点密钥及配置目录权限。'],503);
}
