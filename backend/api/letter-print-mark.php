<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有打印权限。'],403);
    if($_SERVER['REQUEST_METHOD']!=='POST')json_response(['error'=>'仅支持 POST。'],405);
    $input=read_json();$ids=$input['letter_ids']??[];if(!is_array($ids)||!array_is_list($ids)||!$ids||count($ids)>100)throw new InvalidArgumentException('打印清单无效。');foreach($ids as $id)if(!is_int($id)||$id<1)throw new InvalidArgumentException('编号无效。');
    $pdo=db();$pdo->beginTransaction();$ids=array_unique($ids);sort($ids);foreach($ids as $id)pool_letter($pdo,$id,true);
    $units=$input['units']??[];if(!is_array($units)||count($units)>1000)throw new InvalidArgumentException('打印明细无效。');
    foreach($units as $unit){if(!is_array($unit)||!is_string($unit['token']??null)||!is_string($unit['code']??null))throw new InvalidArgumentException('打印明细无效。');$s=$pdo->prepare('SELECT letter_id,code FROM postmark_units WHERE public_token=?');$s->execute([$unit['token']]);$current=$s->fetch();if(!$current||!in_array((int)$current['letter_id'],$ids,true)||$current['code']!==$unit['code'])throw new InvalidArgumentException('编码已变化，请重新生成打印预览。');}
    foreach($ids as $id)$pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,codes_printed) VALUES(?,1) ON DUPLICATE KEY UPDATE codes_printed=1')->execute([$id]);$pdo->commit();json_response(['data'=>['frozen'=>true]]);
}catch(InvalidArgumentException $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();json_response(['error'=>'打印标记保存失败，未进入打印。'],503);}
