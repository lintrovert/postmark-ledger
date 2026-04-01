<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/appearance.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if($_SERVER['REQUEST_METHOD']==='PUT'){
        $data=appearance_validate(read_json());
        db()->prepare('INSERT INTO qsl_appearance_settings (id,copyright_text,icp_number,police_number,police_url) VALUES (1,?,?,?,?) ON DUPLICATE KEY UPDATE copyright_text=VALUES(copyright_text),icp_number=VALUES(icp_number),police_number=VALUES(police_number),police_url=VALUES(police_url)')->execute(array_values($data));
    }elseif($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'不支持的请求方法。'],405);
    json_response(['data'=>appearance_settings()]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Appearance settings failed: '.get_class($e));json_response(['error'=>'页脚设置暂不可用，请检查数据库连接与权限。'],503);}
