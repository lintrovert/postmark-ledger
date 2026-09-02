<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require __DIR__.'/../lib/pooling.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_mode())json_response(['error'=>'求戳信模块尚未启用。'],404);
    if(!postmark_permissions()['cards'])json_response(['error'=>'没有寄送管理权限。'],403);
    $pdo=db();$method=$_SERVER['REQUEST_METHOD'];$id=filter_var($_GET['id']??0,FILTER_VALIDATE_INT);
    if($method==='GET'){
        if($id>0)json_response(['data'=>postmark_get($pdo,$id)]);
        if(isset($_GET['token'])){
            $token=$_GET['token'];if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))throw new InvalidArgumentException('总包二维码无效。');
            $s=$pdo->prepare('SELECT id FROM postmark_letters WHERE public_token=?');$s->execute([$token]);$found=$s->fetchColumn();if(!$found)throw new InvalidArgumentException('本账号下未找到此总包。');json_response(['data'=>postmark_get($pdo,(int)$found)]);
        }
        $kind=$_GET['kind']??'';if(!is_string($kind)||($kind!==''&&!in_array($kind,['postmark','postcard'],true)))throw new InvalidArgumentException('记录类型无效。');
        $view=$_GET['view']??'';if(!in_array($view,['','list','print','export'],true))throw new InvalidArgumentException('列表视图无效。');
        if($view==='list')json_response(['data'=>postmark_page($pdo,$_GET,$kind)]);
        if(in_array($view,['print','export'],true)){
            require_once __DIR__.'/../lib/postmark-print-query.php';
            if($view==='export'){postmark_print_export($pdo,$_GET);exit;}
            require_once __DIR__.'/../lib/postmark-mail.php';
            json_response(['data'=>postmark_print_page($pdo,$_GET)+['mail_enabled'=>postmark_permissions()['notifications']&&!empty(app_config()['mail']['enabled'])&&postmark_mail_settings($pdo)['enabled'],'sync_error'=>'']]);
        }
        $rows=postmark_list($pdo,$kind);
        json_response(['data'=>$rows]);
    }
    if(!in_array($method,['POST','PUT','DELETE'],true))json_response(['error'=>'不支持的请求方法。'],405);
    $input=read_json();$pdo->beginTransaction();
    if($method!=='POST'){$old=postmark_get($pdo,(int)$id,true);if(($input['revision']??null)!==$old['revision'])throw new PostmarkConflict('记录已在其他页面修改，请刷新后重试。');}
    if($method==='DELETE'){
        $s=$pdo->prepare('SELECT COUNT(*) FROM postmark_dispatch_entries e JOIN postmark_units m ON m.id=e.unit_id WHERE m.letter_id=?');$s->execute([$id]);if($s->fetchColumn())throw new PostmarkConflict('此信件已有寄回批次，请先取消未寄出的批次；已寄出记录不能删除。');
        $s=$pdo->prepare("SELECT COUNT(*) FROM postmark_pool_notices n JOIN postmark_pool_members m ON m.id=n.member_id WHERE m.letter_id=? AND n.status='sending'");$s->execute([$id]);if($s->fetchColumn())throw new PostmarkConflict('合寄通知仍在发送，请核查状态后再删除。');
        pool_forget_shares($pdo,(int)$id);$pdo->prepare('DELETE FROM postmark_letters WHERE id=?')->execute([$id]);$pdo->commit();json_response(['data'=>['deleted'=>true]]);
    }
    $data=postmark_input($input, $old ?? null);
    foreach (['sent_date'=>'send_parcels','returned_date'=>'receive_units','delivered_date'=>'receive_units'] as $field=>$permission) {
        if (($data[$field]??null)!==($old[$field]??null) && !postmark_permissions()[$permission]) { $pdo->rollBack();json_response(['error'=>'没有登记此日期的权限。'],403); }
    }
    if($method==='PUT'&&$data['record_kind']!==$old['record_kind'])throw new InvalidArgumentException('已有记录类型不可改变，以免二维码用途变化。');
    if($method==='PUT'&&$old['record_kind']==='postmark'){
        $details=pool_read($pdo,(int)$id);
        if($details['units']&&$data['returned_date']!==$old['returned_date'])throw new PostmarkConflict('请在逐件核收后使用结束整封核收功能登记回收。');
        if($details['units']&&count(array_filter($details['units'],fn($u)=>$u['received_date']))&&$data['sent_date']!==$old['sent_date'])throw new PostmarkConflict('已经核收实物，原寄出日期不可更改。');
    }
    if($method==='POST'){
        $no=($data['record_kind']==='postcard'?'PC-':'PM-').date('Ymd').'-'.strtoupper(bin2hex(random_bytes(4)));$data=['letter_no'=>$no]+$data+['visitor_message'=>'','public_token'=>bin2hex(random_bytes(16))];
        $pdo->prepare('INSERT INTO postmark_letters('.implode(',',array_keys($data)).') VALUES('.implode(',',array_fill(0,count($data),'?')).')')->execute(array_values($data));$id=(int)$pdo->lastInsertId();
    }else{
        if ($data['record_kind']==='postmark' && ($old['outbound_carrier']!==$data['outbound_carrier'] || $old['tracking_number']!==$data['tracking_number'] || !$data['sent_date'])) {
            $pdo->prepare('DELETE FROM postmark_tracking_cache WHERE letter_id=?')->execute([$id]);
        }
        if ($data['record_kind']==='postmark' && ($old['return_carrier']!==$data['return_carrier'] || $old['return_tracking_number']!==$data['return_tracking_number'] || !$data['sent_date'])) $pdo->prepare('DELETE FROM postmark_return_tracking WHERE letter_id=?')->execute([$id]);
        $pdo->prepare('UPDATE postmark_letters SET '.implode(',',array_map(fn($k)=>$k.'=?',array_keys($data))).',revision=revision+1 WHERE id=?')->execute([...array_values($data),$id]);
    }
    if ($data['record_kind']==='postmark') {
        $scope=$input['destination_scope']??($old['destination_scope']??($method==='PUT'?'existing':'domestic'));
        if (!in_array($scope,['domestic','international','existing'],true)) throw new InvalidArgumentException('寄递范围无效。');
        if ($scope!=='existing') {
            $country=$scope==='international'?($input['destination_country']??$old['destination_country']??''):'中国大陆';
            if (!is_string($country)||mb_strlen($country)>100) throw new InvalidArgumentException('国家或地区过长。');
            $pdo->prepare('INSERT INTO postmark_destinations(letter_id,scope,country) VALUES(?,?,?) ON DUPLICATE KEY UPDATE scope=VALUES(scope),country=VALUES(country)')->execute([$id,$scope,trim($country)]);
        }
    }
    if($data['record_kind']==='postmark')pool_sync_shares($pdo,(int)$id);
    $pdo->commit();json_response(['data'=>postmark_get($pdo,$id)],$method==='POST'?201:200);
}catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();if($e instanceof PostmarkConflict)json_response(['error'=>$e->getMessage()],409);if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);error_log('Postmark record failure: '.get_class($e));json_response(['error'=>'求戳信记录暂时不可用。'],503);}
