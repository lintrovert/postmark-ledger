<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require_once __DIR__.'/../lib/rate-limit.php';
handle_cors();header('Cache-Control: no-store');header('Referrer-Policy: no-referrer');
try{
    if(!postmark_permissions()['cards'])json_response(['error'=>'此入口暂不可用。'],404);
    $pdo=db();$token=$_GET['token']??'';$unitMode=($_GET['unit']??'')==='1';
    if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))json_response(['error'=>'二维码无效。'],404);
    if($unitMode){$s=$pdo->prepare('SELECT id,letter_id,code,item_id FROM postmark_units WHERE public_token=?');$s->execute([$token]);$unit=$s->fetch();if(!$unit)json_response(['error'=>'二维码无效。'],404);$s=$pdo->prepare("SELECT id,letter_no,requested_postmark,address,institution_name,sent_date,returned_date FROM postmark_letters WHERE id=? AND record_kind='postmark'");$s->execute([$unit['letter_id']]);}
    else{$s=$pdo->prepare("SELECT id,letter_no,requested_postmark,address,institution_name,sent_date,returned_date FROM postmark_letters WHERE public_token=? AND record_kind='postmark'");$s->execute([$token]);}
    $letter=$s->fetch();if(!$letter)json_response(['error'=>'二维码无效。'],404);
    if($_SERVER['REQUEST_METHOD']==='POST'){
        postmark_rate_limit($pdo,'postmark-message','POST');$input=read_json();$message=$input['message']??null;
        if(!is_string($message)||trim($message)===''||mb_strlen($message)>1000||str_contains($message,"\0"))throw new InvalidArgumentException('留言须为 1–1000 字。');
        $pdo->prepare('INSERT INTO postmark_unit_messages(letter_id,unit_id,message) VALUES(?,?,?)')->execute([$letter['id'],$unit['id']??null,trim($message)]);json_response(['data'=>['message'=>'留言已保存，寄出者可在管理页面查看。']]);
    }
    if($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'不支持的请求方法。'],405);
    $s=$pdo->prepare('SELECT u.code,u.received_date,u.delivered_date,i.mailing_mode,i.name AS carrier,i.stamp_name,i.stamp_number,(SELECT b.sent_date FROM postmark_dispatch_batches b JOIN postmark_dispatch_entries e ON e.batch_id=b.id WHERE e.unit_id=u.id) AS dispatch_date FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id WHERE u.letter_id=?'.($unitMode?' AND u.id=?':'').' ORDER BY u.id');$s->execute($unitMode?[$letter['id'],$unit['id']]:[$letter['id']]);$items=$s->fetchAll();
    foreach($items as &$item){$item['display_code']=$unitMode?$item['code']:preg_replace('/^[0-9]{8}-/','',$item['code']);}unset($item);
    $s=$pdo->prepare('SELECT contact_enabled,contact_wechat,contact_phone,contact_address FROM postmark_pool_plans WHERE letter_id=?');$s->execute([$letter['id']]);$settings=$s->fetch();$contact=[];
    if($settings&&!empty($settings['contact_enabled']))foreach(['wechat','phone','address'] as $key)if($settings['contact_'.$key]!=='')$contact[$key]=$settings['contact_'.$key];
    $participantMode=!!$letter['returned_date']||($unitMode&&($items[0]['mailing_mode']??'')==='direct'&&!!$letter['sent_date']);if($participantMode){unset($letter['address'],$contact['address']);}$letter['sender_id']=$GLOBALS['platform_tenant']['id']??'root';$letter['participant_mode']=$participantMode;unset($letter['id']);json_response(['data'=>['letter'=>$letter,'items'=>$items,'contact'=>$contact,'package'=>!$unitMode]]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){error_log('Public postmark information failed: '.get_class($e));json_response(['error'=>'求戳信息暂不可用。'],503);}
