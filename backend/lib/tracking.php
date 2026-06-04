<?php
declare(strict_types=1);
require_once __DIR__.'/credential-vault.php';
require_once __DIR__.'/tracking-providers.php';

function tracking_settings(PDO $root,bool $lock=false): array {
    $s=$root->query('SELECT * FROM postmark_tracking_settings WHERE id=1'.($lock?' FOR UPDATE':''))->fetch();
    foreach (['auto_enabled','participant_refresh'] as $key) $s[$key]=(bool)$s[$key];
    $s['interval_minutes']=(int)$s['interval_minutes'];
    return $s;
}

function tracking_save_settings(PDO $root,array $input): void {
    $provider=$input['provider']??null;
    $minutes=filter_var($input['interval_minutes']??0,FILTER_VALIDATE_INT);
    if (!in_array($provider,['','17track','51tracking','kuaidi100'],true) || !$minutes || $minutes<30 || $minutes>10080)
        throw new InvalidArgumentException('请选择接口，查询间隔可设为 30 至 10080 分钟。');
    foreach (['auto_enabled','participant_refresh'] as $flag) if (!is_bool($input[$flag]??null)) throw new InvalidArgumentException('查询开关无效。');
    $prefixes=$input['plain_prefixes']??null;
    if (!is_string($prefixes) || mb_strlen($prefixes)>512) throw new InvalidArgumentException('平信前缀过长。');
    $parts=preg_split('/[\s,，]+/u',trim($prefixes),-1,PREG_SPLIT_NO_EMPTY);
    foreach ($parts as $part) if (!preg_match('/^[0-9]{1,13}$/D',$part)) throw new InvalidArgumentException('平信前缀须为 1 至 13 位数字。');
    $root->beginTransaction();
    try {
        $s=tracking_settings($root,true);
        $keys=$s['credentials']?vault_open('tracking-providers',$s['credentials']):[];
        if ($provider!=='') {
            foreach ($provider==='kuaidi100'?['key','customer']:['key'] as $field) {
                $value=$input[$field]??'';
                if (!is_string($value) || ($value!=='' && !preg_match('/^[!-~]{1,256}$/D',$value))) throw new InvalidArgumentException('接口凭据格式无效。');
                if ($value!=='') $keys[$provider][$field]=$value;
                if (empty($keys[$provider][$field])) throw new InvalidArgumentException('请填写所选接口的凭据。');
            }
        } elseif ($input['auto_enabled']) throw new InvalidArgumentException('请先配置查询接口，再启用自动查询。');
        $root->prepare('UPDATE postmark_tracking_settings SET provider=?,auto_enabled=?,participant_refresh=?,interval_minutes=?,plain_prefixes=?,credentials=? WHERE id=1')
            ->execute([$provider,(int)$input['auto_enabled'],(int)$input['participant_refresh'],$minutes,implode(',',array_unique($parts)),$keys?vault_seal('tracking-providers',$keys):null]);
        $root->commit();
    } catch (Throwable $e) { $root->rollBack(); throw $e; }
}

// Identifiers below are internal constants, never request values.
function tracking_leg(string $leg): array {
    return match ($leg) {
        'outbound'=>['postmark_letters','postmark_tracking_cache','letter_id','outbound_carrier','tracking_number','returned_date'],
        'return'=>['postmark_letters','postmark_return_tracking','letter_id','return_carrier','return_tracking_number','returned_date'],
        'batch'=>['postmark_dispatch_batches','postmark_batch_tracking','batch_id','carrier','tracking_number','delivered_date'],
        default=>throw new InvalidArgumentException('物流行程无效。')
    };
}

function tracking_letter(PDO $db,int $id,string $leg,bool $lock=false): array {
    [$table,,,$carrier,$number,$finished]=tracking_leg($leg);
    $where=$leg==='batch'?'':" AND record_kind='postmark'";
    $q=$db->prepare("SELECT id,$carrier AS outbound_carrier,$number AS tracking_number,sent_date,$finished AS returned_date FROM $table WHERE id=?".$where.($lock?' FOR UPDATE':''));
    $q->execute([$id]);
    $row=$q->fetch();
    if (!$row) throw new InvalidArgumentException('找不到此物流记录。');
    return $row;
}
function tracking_fingerprint(array $letter): string {
    return hash('sha256',$letter['outbound_carrier'].'|'.$letter['tracking_number']);
}
function tracking_snapshot(PDO $db,int $id,array $settings,bool $allow,string $leg='outbound',bool $diagnostics=false): array {
    [, $table,$key]=tracking_leg($leg);
    $letter=tracking_letter($db,$id,$leg);
    $number=$letter['tracking_number'];
    $carrier=$letter['outbound_carrier'];
    $plain=tracking_plain($carrier,$number,$settings['plain_prefixes']);
    $q=$db->prepare("SELECT updated,result,attempted,delivered,last_error FROM $table WHERE $key=? AND fingerprint=?");
    $q->execute([$id,tracking_fingerprint($letter)]);
    $cache=$q->fetch();
    $eligible=!$plain && $number!=='' && $letter['sent_date'];
    return ['carrier'=>tracking_carriers()[$carrier][0],'number'=>$number,'service'=>$carrier==='china-post'?($plain?'平信':'挂号件'):'快递',
        'reason'=>!$letter['sent_date']?'尚未登记寄出':($plain?'平信不提供物流轨迹':($number===''?'尚未填写寄出单号':($settings['provider']===''?'管理员尚未启用查询接口':''))),
        'can_refresh'=>(bool)($allow && $eligible && $settings['provider']!==''),
        'last_error'=>$diagnostics && $eligible ? ($cache['last_error']??''):'',
        'refresh_after'=>$allow && $eligible && $cache ? gmdate(DATE_ATOM,$cache['attempted']+tracking_cooldown($settings['provider'])):null,
        'auto_due'=>$diagnostics && $settings['auto_enabled'] && $eligible && !$letter['returned_date'] && $cache && !$cache['delivered'] ? gmdate(DATE_ATOM,$cache['attempted']+60*$settings['interval_minutes']):null,
        'updated_at'=>$eligible && !empty($cache['updated'])?gmdate(DATE_ATOM,(int)$cache['updated']):null,
        'result'=>$eligible && !empty($cache['result'])?json_decode($cache['result'],true):null];
}

function tracking_cooldown(string $provider): int {return $provider==='kuaidi100'?1800:60;}

function tracking_refresh(PDO $db,int $id,array $settings,bool $scheduled=false,?callable $lookup=null,string $leg='outbound'): void {
    [, $table,$key]=tracking_leg($leg);
    $lookup??='tracking_lookup';
    $provider=$settings['provider'];
    if ($provider==='') throw new InvalidArgumentException('管理员尚未启用查询接口。');
    $db->beginTransaction();
    try {
        $letter=tracking_letter($db,$id,$leg,true);
        $number=$letter['tracking_number'];
        $carrier=$letter['outbound_carrier'];
        if (!$letter['sent_date'] || $number==='' || tracking_plain($carrier,$number,$settings['plain_prefixes']))
            throw new InvalidArgumentException('仅已寄出的非平信件支持查询。');
        $fp=tracking_fingerprint($letter);
        $q=$db->prepare("SELECT * FROM $table WHERE $key=? AND fingerprint=?");
        $q->execute([$id,$fp]);
        $cache=$q->fetch();
        $now=time();
        $min=$scheduled?$settings['interval_minutes']*60:tracking_cooldown($provider);
        if ($scheduled && ($letter['returned_date'] || !empty($cache['delivered']))) { $db->commit(); return; }
        if ($cache && $now-(int)$cache['attempted']<$min) throw new InvalidArgumentException('刚刚查询过，请稍后再刷新。');
        if (!$cache) $db->prepare("DELETE FROM $table WHERE $key=?")->execute([$id]);
        $db->prepare("INSERT INTO $table($key,fingerprint,attempted) VALUES(?,?,?) ON DUPLICATE KEY UPDATE attempted=VALUES(attempted)")->execute([$id,$fp,$now]);
        $db->commit();
    } catch (Throwable $e) { $db->rollBack(); throw $e; }
    try {
        $keys=vault_open('tracking-providers',$settings['credentials']);
        $result=$lookup($provider,$keys[$provider],$carrier,$number);
    } catch (Throwable $e) {
        $reason=in_array($e->getMessage(),['credentials','quota','number','rate','no_trace','network'],true)?$e->getMessage():'provider';
        $db->prepare("UPDATE $table SET last_error=? WHERE $key=? AND fingerprint=? AND attempted=?")->execute([$reason,$id,$fp,$now]);
        throw $e;
    }
    $db->prepare("UPDATE $table SET last_error='',updated=?,delivered=?,result=? WHERE $key=? AND fingerprint=? AND attempted=?")
        ->execute([time(),(int)$result['delivered'],json_encode($result,JSON_THROW_ON_ERROR|JSON_UNESCAPED_UNICODE),$id,$fp,$now]);
}
