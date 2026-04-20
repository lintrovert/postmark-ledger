<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/postmark-amap.php';
handle_cors();
require_admin();
if (!postmark_mode() || !postmark_permissions()['cards']) json_response(['error'=>'没有求戳信管理权限。'],403);
if ($_SERVER['REQUEST_METHOD'] !== 'POST') json_response(['error'=>'请提交邮局查询。'],405);
$input = read_json();
if (!is_string($input['keyword'] ?? null) || !is_string($input['city'] ?? '')) json_response(['error'=>'查询内容无效。'],422);
try {
    $key = $GLOBALS['platform_root_config']['maps']['amap_key'] ?? '';
    $rows = postmark_amap_search(trim($input['keyword']), trim($input['city'] ?? ''), $key);
    json_response(['data'=>$rows]);
} catch (InvalidArgumentException $error) { json_response(['error'=>$error->getMessage()],422); }
catch (RuntimeException $error) { json_response(['error'=>$error->getMessage()],502); }
catch (Throwable $error) { json_response(['error'=>'邮局查询暂不可用，可继续手动填写。'],503); }
