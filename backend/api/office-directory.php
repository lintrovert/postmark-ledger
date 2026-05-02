<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/postmark-spb.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();
if (!postmark_permissions()['cards']) json_response(['error'=>'没有地址簿访问权限。'],403);
$tenant=$GLOBALS['platform_tenant']??null;
$admin=empty($tenant);
try {
    if ($_SERVER['REQUEST_METHOD']==='GET') {
        if (isset($_GET['downloaded'])) {
            $scope=$_GET['scope']??'all';
            if (!is_string($scope)) throw new InvalidArgumentException('区域无效。');
            $file=(function_exists('postmark_demo_user') && postmark_demo_user($tenant))?POSTMARK_DEMO_DIRECTORY:SPB_DATABASE;
            json_response(['data'=>spb_downloaded_areas($scope,$file)]);
        }
        if (isset($_GET['areas'])) json_response(['data'=>spb_areas()]);
        json_response(['data'=>['can_manage'=>$admin]]);
    }
    if ($_SERVER['REQUEST_METHOD']!=='POST') json_response(['error'=>'请求方式无效。'],405);
    if (!$admin) json_response(['error'=>'仅管理员可修改共享名录。'],403);
    $input=read_json();
    spb_install_directory();
    $db=new PDO('sqlite:'.SPB_DATABASE,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
    spb_edit_office($db,$input);
    json_response(['data'=>['can_manage'=>true]]);
} catch (DomainException $e) { json_response(['error'=>$e->getMessage()],409); }
catch (InvalidArgumentException $e) { json_response(['error'=>$e->getMessage()],422); }
catch (Throwable $e) { json_response(['error'=>'无法读取或保存邮局名录，请检查文件权限及 SQLite 扩展。'],503); }
