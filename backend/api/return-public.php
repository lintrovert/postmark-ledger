<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/unit-state.php';
handle_cors();header('Cache-Control: no-store');header('Referrer-Policy: no-referrer');
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'此总包入口暂不可用。'],404);
    if($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'仅支持读取。'],405);
    $token=$_GET['token']??'';if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))throw new InvalidArgumentException('总包二维码无效。');
    $pdo=db();$s=$pdo->prepare('SELECT id,batch_no,sent_date,status,delivered_date FROM postmark_dispatch_batches WHERE public_token=?');$s->execute([$token]);$batch=$s->fetch();if(!$batch)json_response(['error'=>'总包不存在。'],404);
    $s=$pdo->prepare('SELECT u.code,i.name AS carrier,i.stamp_name,u.recipient_status,l.sent_date AS origin_sent_date,l.returned_date FROM postmark_units u JOIN postmark_dispatch_entries e ON e.unit_id=u.id JOIN postmark_pool_items i ON i.id=u.item_id JOIN postmark_letters l ON l.id=u.letter_id WHERE e.batch_id=? ORDER BY u.id');$s->execute([$batch['id']]);$items=$s->fetchAll();foreach($items as &$item)$item['display_code']=preg_replace('/^[0-9]{8}-/','',$item['code']);unset($item);unset($batch['id']);
    json_response(['data'=>['batch'=>$batch,'items'=>$items,'count'=>count($items),'sender_id'=>pool_owner(),'owner'=>pool_owner()]]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){json_response(['error'=>'寄回总包暂不可用。'],503);}
