<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/rate-limit.php';
require_once __DIR__.'/../lib/letter-ai-settings.php';
require_once __DIR__.'/../lib/letter-ai-candidates.php';

handle_cors();
header('Cache-Control: no-store');
require_admin();
$permissions = postmark_permissions();
if (!postmark_mode() || !$permissions['cards'] || !$permissions['manage_records']) {
    json_response(['error'=>'没有求戳信录入权限。'],403);
}

try {
    if ($_SERVER['REQUEST_METHOD'] === 'GET') {
        $config = letter_ai_settings();
        json_response(['data'=>['enabled'=>$config['enabled'],'model'=>$config['model'],
            'mock'=>$config['mock'],'can_manage'=>empty($GLOBALS['platform_tenant'])]]);
    }
    if ($_SERVER['REQUEST_METHOD'] !== 'POST') json_response(['error'=>'请提交留言或查询条件。'],405);
    $input = read_json();
    $action = $input['action'] ?? '';
    if (!in_array($action,['extract','search','map','review'],true)) throw new InvalidArgumentException('请选择建单助手的操作。');
    $pdo = db();
    if ($action === 'extract') {
        $message = $input['message'] ?? null;
        $previous = $input['previous'] ?? null;
        if (!is_string($message) || ($previous!==null && !is_array($previous))) {
            throw new InvalidArgumentException('请检查留言和原草稿格式。');
        }
        if (trim($message)==='' || mb_strlen($message)>4000) throw new InvalidArgumentException('请输入 1 至 4000 字的求戳信留言。');
        $config = letter_ai_settings();
        if (!$config['enabled']) json_response(['error'=>'本站尚未启用建单助手，可继续手动填写。'],503);
        postmark_rate_limit($pdo,'letter-ai-extract','POST');
        $draft = letter_ai_extract($config, $message, $previous);
    } else {
        if (!is_array($input['draft'] ?? null)) throw new InvalidArgumentException('请提供要查询的草稿。');
        $draft = letter_ai_validate_draft($input['draft']);
        if ($action === 'review') {
            // 以确认前实际填写的邮局、地址及明细复查，覆盖手填和修改候选的情况。
            $office = $input['office'] ?? [];
            foreach (['institution_name'=>160,'address'=>2000] as $field=>$limit) {
                if (!is_string($office[$field] ?? null) || trim($office[$field])==='' || mb_strlen($office[$field])>$limit) {
                    throw new InvalidArgumentException('请核实收件资料。');
                }
            }
            json_response(['data'=>['similar'=>letter_ai_similar_letter($pdo, [$office], $draft['items'])]]);
        }
        if ($action === 'map') postmark_rate_limit($pdo,'letter-ai-map','POST');
    }
    // 名录和历史只在本地匹配，不把工具返回值交给模型。地图只接受单独的用户操作。
    $choice=$action==='map' ? ($input['landmark_id']??'') : '';
    if (!is_string($choice) || !preg_match('/^[a-zA-Z0-9_-]{0,80}$/D',$choice)) throw new InvalidArgumentException('地标选择无效。');
    $match = letter_ai_candidates($pdo, $draft, $action === 'map',landmarkId:$choice);
    json_response(['data'=>['draft'=>$draft] + $match]);
} catch (InvalidArgumentException $e) {
    json_response(['error'=>$e->getMessage()],422);
} catch (LetterAiModelError $e) {
    json_response(['error'=>$e->getMessage()],502);
} catch (Throwable $e) {
    error_log('Letter assistant failure: '.get_class($e));
    json_response(['error'=>'建单助手暂不可用，请稍后重试或继续手动填写。'],503);
}
