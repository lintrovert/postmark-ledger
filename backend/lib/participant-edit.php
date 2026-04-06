<?php
declare(strict_types=1);
require_once __DIR__.'/pooling.php';
function participant_update(string $identity,array $input): void {
    $owner=$input['owner']??null;$id=$input['letter_id']??null;
    if(!is_string($owner)||($owner!=='root'&&!preg_match('/^[a-f0-9]{32}$/D',$owner))||!is_int($id)||$id<1)throw new InvalidArgumentException('参与记录无效。');
    $s=platform_db()->prepare('SELECT 1 FROM postmark_pool_shares WHERE owner=? AND letter_id=? AND participant_id=?');$s->execute([$owner,$id,$identity]);if(!$s->fetchColumn())throw new InvalidArgumentException('没有此参与记录。');
    $database=$GLOBALS['platform_root_config']['db'];
    if($owner!=='root'){$user=platform_user($owner);if(!$user||$user['status']!=='active'||$user['database_name']!=='postmark_u_'.$owner)throw new InvalidArgumentException('寄出者账号暂不可用。');$database['database']=$user['database_name'];}
    $pdo=new PDO(sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4',$database['host'],$database['port'],$database['database']),$database['username'],$database['password'],[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC,PDO::ATTR_EMULATE_PREPARES=>false]);
    $savedTenant=$GLOBALS['platform_tenant']??null;
    // Shares must remain owned by the organizer while this scoped transaction edits their data.
    $GLOBALS['platform_tenant']=$owner==='root'?null:['id'=>$owner];
    $pdo->beginTransaction();try{
        $letter=pool_letter($pdo,$id,true);if(($input['revision']??null)!==$letter['revision'])throw new PostmarkConflict('参与资料已更新，请刷新后重试。');
        $s=$pdo->prepare('SELECT * FROM postmark_pool_members WHERE letter_id=? AND participant_id=?');$s->execute([$id,$identity]);$member=$s->fetch();if(!$member)throw new InvalidArgumentException('参与记录已移除。');
        $s=$pdo->prepare("SELECT COUNT(*) FROM postmark_units u JOIN postmark_dispatch_entries e ON e.unit_id=u.id JOIN postmark_dispatch_batches b ON b.id=e.batch_id WHERE u.member_id=? AND b.status='sent'");$s->execute([$member['id']]);if($s->fetchColumn())throw new PostmarkConflict('已有物品寄回给您，此参与记录的全部信息已锁定。');
        if($letter['sent_date']){$s=$pdo->prepare("SELECT COUNT(*) FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id WHERE u.member_id=? AND i.mailing_mode='direct'");$s->execute([$member['id']]);if($s->fetchColumn())throw new PostmarkConflict('已有实寄件寄给您，此参与记录的全部信息已锁定。');}
        $allowed=['owner','letter_id','revision','return_address','quantities'];foreach(array_keys($input) as $key)if(!in_array($key,$allowed,true))throw new InvalidArgumentException('参与人只能修改自己的地址和数量。');
        if(array_key_exists('quantities',$input)){
            $details=pool_read($pdo,$id);if($letter['sent_date']||$details['locked'])throw new PostmarkConflict('求戳信已寄出或开始核收，不能修改数量。');
            $requested=$input['quantities'];if(!is_array($requested)||!array_is_list($requested)||!$requested)throw new InvalidArgumentException('数量明细无效。');$seen=[];
            foreach($requested as $entry){
                if(!is_array($entry)||!is_int($entry['item_id']??null)||isset($seen[$entry['item_id']]))throw new InvalidArgumentException('载体编号无效。');$itemId=$entry['item_id'];$seen[$itemId]=true;$quantity=pool_quantity($entry['quantity']??null,true);
                $s=$pdo->prepare('SELECT id FROM postmark_pool_items WHERE id=? AND letter_id=?');$s->execute([$itemId,$id]);if(!$s->fetchColumn())throw new InvalidArgumentException('载体不属于本封信。');
                $s=$pdo->prepare('SELECT id FROM postmark_units WHERE item_id=? AND member_id=? ORDER BY id');$s->execute([$itemId,$member['id']]);$own=$s->fetchAll(PDO::FETCH_COLUMN);
                if($quantity<count($own))foreach(array_slice($own,$quantity) as $unitId)$pdo->prepare('UPDATE postmark_units SET member_id=NULL WHERE id=?')->execute([$unitId]);
                if($quantity>count($own)){$s=$pdo->prepare('SELECT id FROM postmark_units WHERE item_id=? AND member_id IS NULL ORDER BY id');$s->execute([$itemId]);$free=$s->fetchAll(PDO::FETCH_COLUMN);$need=$quantity-count($own);if(count($free)<$need)throw new InvalidArgumentException('可分配数量不足，不能占用其他参与人的物品。');foreach(array_slice($free,0,$need) as $unitId)$pdo->prepare('UPDATE postmark_units SET member_id=? WHERE id=?')->execute([$member['id'],$unitId]);}
                $pdo->prepare('INSERT INTO postmark_pool_allocations(member_id,item_id,quantity) VALUES(?,?,?) ON DUPLICATE KEY UPDATE quantity=VALUES(quantity)')->execute([$member['id'],$itemId,$quantity]);
            }
        }
        if(array_key_exists('return_address',$input)){
            $address=pool_text($input['return_address'],2000,'回信地址');$pdo->prepare('UPDATE postmark_pool_members SET return_address=? WHERE id=?')->execute([$address,$member['id']]);
            $pdo->prepare("UPDATE postmark_dispatch_batches b JOIN postmark_dispatch_entries e ON e.batch_id=b.id JOIN postmark_units u ON u.id=e.unit_id SET b.return_address=?,b.revision=b.revision+1 WHERE u.member_id=? AND b.status='draft'")->execute([$address,$member['id']]);
        }
        $pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$id]);pool_sync_shares($pdo,$id);$pdo->commit();
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}finally{if($savedTenant===null)unset($GLOBALS['platform_tenant']);else $GLOBALS['platform_tenant']=$savedTenant;}
}
