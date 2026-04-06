<?php
declare(strict_types=1);
require_once __DIR__.'/pooling.php';
function unit_find(PDO $pdo,array $input): array {
    $token=$input['token']??'';$code=$input['code']??'';
    if(is_string($token)&&preg_match('/^[a-f0-9]{32}$/D',$token)){$s=$pdo->prepare('SELECT * FROM postmark_units WHERE public_token=?');$s->execute([$token]);}
    elseif(is_string($code)&&$code!==''&&mb_strlen($code)<=200){$s=$pdo->prepare('SELECT * FROM postmark_units WHERE code=?');$s->execute([$code]);}
    else throw new InvalidArgumentException('请扫描单件二维码或输入完整编码。');
    $unit=$s->fetch();if(!$unit)throw new InvalidArgumentException('本账号下未找到此件。');return $unit;
}
function unit_receive(PDO $pdo,array $input): array {
    $package=($input['package']??false)===true;
    if($package){$token=$input['token']??'';if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))throw new InvalidArgumentException('总包二维码无效。');$s=$pdo->prepare("SELECT id FROM postmark_letters WHERE public_token=? AND record_kind='postmark'");$s->execute([$token]);$id=(int)$s->fetchColumn();if(!$id)throw new InvalidArgumentException('本账号下没有此总包。');}
    else{$unit=unit_find($pdo,$input);$id=(int)$unit['letter_id'];}
    $pdo->beginTransaction();try{
        $letter=pool_letter($pdo,$id,true);$date=postmark_date($input['received_date']??date('Y-m-d'));if(!$date)throw new InvalidArgumentException('核收日期无效。');
        if(($input['confirmed']??false)!==true)throw new InvalidArgumentException('请通过内部核收工具确认收到。');
        $ids=$package?($input['unit_ids']??[]):[(int)$unit['id']];if(!is_array($ids)||!array_is_list($ids)||count($ids)>1000)throw new InvalidArgumentException('核收清单无效。');
        $units=[];foreach(array_unique($ids) as $unitId){if(!is_int($unitId)||$unitId<1)throw new InvalidArgumentException('单件编号无效。');$s=$pdo->prepare('SELECT u.*,i.mailing_mode FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id WHERE u.id=? AND u.letter_id=?');$s->execute([$unitId,$id]);$row=$s->fetch();if(!$row)throw new InvalidArgumentException('总包不匹配。');if($row['mailing_mode']==='direct')throw new InvalidArgumentException('实寄件由对应参与人直接签收，不计入总包核收。');$units[]=$row;}
        unit_parent_received($pdo,$id,$date);
        $changed=false;foreach($units as $row)if($row['origin_status']!=='received'){unit_state_add($pdo,(int)$row['id'],'origin','received',$date,pool_owner());$changed=true;}
        if(($input['finish']??false)===true){$pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,inventory_closed) VALUES(?,1) ON DUPLICATE KEY UPDATE inventory_closed=1')->execute([$id]);$changed=true;}
        if($changed)$pdo->prepare('UPDATE postmark_letters SET revision=revision+1 WHERE id=?')->execute([$id]);pool_sync_shares($pdo,$id);$pdo->commit();return pool_read($pdo,$id);
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
