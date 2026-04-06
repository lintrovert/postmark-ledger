<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/unit-state.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有管理权限。'],403);
    if($_SERVER['REQUEST_METHOD']!=='DELETE')json_response(['error'=>'仅支持删除。'],405);
    $input=read_json();if(!is_int($input['unit_id']??null)||!is_int($input['revision']??null))throw new InvalidArgumentException('编号或版本无效。');json_response(['data'=>unit_delete_unmailed(db(),$input['unit_id'],$input['revision'])]);
}catch(PostmarkConflict $e){json_response(['error'=>$e->getMessage()],409);}
catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){json_response(['error'=>'单件删除暂不可用。'],503);}
