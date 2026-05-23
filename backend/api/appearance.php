<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/appearance.php';
require_once __DIR__.'/../lib/site-url.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if($_SERVER['REQUEST_METHOD']==='PUT'){
        $input=read_json();
        if(array_key_exists('site_url',$input)){
            platform_root_only();
            $origin=website_origin($input['site_url']);
            platform_db()->prepare('INSERT INTO qsl_platform_settings (id,site_url) VALUES (1,?) ON DUPLICATE KEY UPDATE site_url=VALUES(site_url)')->execute([$origin]);
            json_response(['data'=>['site_url'=>$origin]]);
        }
        $data=appearance_validate($input);
        db()->prepare('INSERT INTO qsl_appearance_settings (id,copyright_text,icp_number,police_number,police_url) VALUES (1,?,?,?,?) ON DUPLICATE KEY UPDATE copyright_text=VALUES(copyright_text),icp_number=VALUES(icp_number),police_number=VALUES(police_number),police_url=VALUES(police_url)')->execute(array_values($data));
    }elseif($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'不支持的请求方法。'],405);
    json_response(['data'=>appearance_settings()+(empty($GLOBALS['platform_tenant'])?['site_url'=>website_url()]:[])]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Appearance settings failed: '.get_class($e));json_response(['error'=>'页脚设置暂不可用，请检查数据库连接与权限。'],503);}
