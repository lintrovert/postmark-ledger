<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/postmark-amap.php';
handle_cors();
require_admin();
if (!postmark_mode() || !postmark_permissions()['cards']) json_response(['error'=>'没有求戳信管理权限。'],403);
if ($_SERVER['REQUEST_METHOD'] !== 'POST') json_response(['error'=>'请提交邮局查询。'],405);
$input = read_json();
if (($input['action'] ?? '') === 'spb-search') {
    require_once __DIR__.'/../lib/postmark-spb.php';
    header('Cache-Control: no-store');
    $demo = function_exists('postmark_demo_user') && postmark_demo_user($GLOBALS['platform_tenant']??null);
    try { json_response(['data'=>spb_catalog_search($input,$demo?POSTMARK_DEMO_DIRECTORY:SPB_DATABASE)]); }
    catch (InvalidArgumentException $e) { json_response(['error'=>$e->getMessage()],422); }
    catch (Throwable $e) { json_response(['error'=>'无法读取邮局名录。'],503); }
}
if (($input['action'] ?? '') === 'address-book') {
    require_once __DIR__.'/../lib/postmark-office-book.php';
    header('Cache-Control: no-store');
    try { json_response(['data'=>postmark_office_book(db(), $input)]); }
    catch (InvalidArgumentException $error) { json_response(['error'=>$error->getMessage()],422); }
    catch (Throwable $error) { json_response(['error'=>'地址簿暂时无法读取，请重试或手动填写。'],503); }
}
if (($input['action'] ?? '') === 'regional-postcode') {
    $address = $input['address'] ?? '';
    if (!is_string($address) || mb_strlen($address) > 2000) json_response(['error'=>'收件地址无效。'],422);
    json_response(['data'=>postmark_address_postcode($address)]);
}
if (!is_string($input['keyword'] ?? null) || !is_string($input['city'] ?? '')) json_response(['error'=>'查询内容无效。'],422);
try {
    $key = $GLOBALS['platform_root_config']['maps']['amap_key'] ?? '';
    $rows = postmark_amap_search(trim($input['keyword']), trim($input['city'] ?? ''), $key);
    json_response(['data'=>$rows]);
} catch (InvalidArgumentException $error) { json_response(['error'=>$error->getMessage()],422); }
catch (RuntimeException $error) { json_response(['error'=>$error->getMessage()],502); }
catch (Throwable $error) { json_response(['error'=>'邮局查询暂不可用，可继续手动填写。'],503); }
