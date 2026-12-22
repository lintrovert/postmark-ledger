<?php
declare(strict_types=1);
require_once __DIR__.'/postmark-mode.php';
require_once __DIR__.'/postmark-postcodes.php';
function postmark_mail_language($language): string {
    if (!in_array($language,['zh','en','ja','fr','ru'],true)) throw new InvalidArgumentException('邮件语言无效。');
    return $language;
}
class PostmarkConflict extends RuntimeException {}
function postmark_date($value): ?string {
    if($value===null||$value==='')return null;
    if(!is_string($value)||!preg_match('/^[0-9]{4}-[0-9]{2}-[0-9]{2}$/D',$value))throw new InvalidArgumentException('日期须为 YYYY-MM-DD。');
    $date=DateTimeImmutable::createFromFormat('!Y-m-d',$value);if(!$date||$date->format('Y-m-d')!==$value||$value<'1900-01-01')throw new InvalidArgumentException('日期无效。');return $value;
}
function postmark_input(array $input, ?array $previous = null): array {
    $kind=$input['record_kind']??'postmark';if(!in_array($kind,['postmark','postcard'],true))throw new InvalidArgumentException('记录类型无效。');$out=['record_kind'=>$kind];
    foreach(['institution_name'=>160,'recipient_name'=>128,'postal_code'=>20,'address'=>2000,'requested_postmark'=>255,'postcard_subject'=>255,'tracking_number'=>128,'return_tracking_number'=>128,'return_address'=>2000,'notification_email'=>254,'notes'=>4000] as $key=>$max){$value=$input[$key]??'';if(!is_string($value)||mb_strlen($value)>$max||str_contains($value,"\0"))throw new InvalidArgumentException('字段无效或过长：'.$key);$out[$key]=trim($value);}
    if($out['institution_name']==='')throw new InvalidArgumentException($kind==='postmark'?'请填写邮局或机构名称。':'请填写明信片收件人或收件机构。');
    if ($kind==='postcard') $out['mail_language']=postmark_mail_language($input['mail_language']??$previous['mail_language']??'zh');
    if ($kind === 'postmark') {
        require_once __DIR__.'/tracking-carriers.php';
        $carrier = $input['outbound_carrier'] ?? $previous['outbound_carrier'] ?? 'china-post';
        if (!is_string($carrier) || !isset(tracking_carriers()[$carrier])) throw new InvalidArgumentException('请选择物流公司。');
        if ($carrier !== 'china-post' && !empty($input['sent_date']) && $out['tracking_number'] === '') throw new InvalidArgumentException('请填写此物流公司的寄出单号。');
        $out['outbound_carrier'] = $carrier;
        $returnCarrier=$input['return_carrier']??$previous['return_carrier']??'china-post';
        if (!is_string($returnCarrier) || !isset(tracking_carriers()[$returnCarrier])) throw new InvalidArgumentException('请选择回邮物流公司。');
        $out['return_carrier']=$returnCarrier;
        $out['notification_email'] = '';
        $scope = $input['destination_scope'] ?? ($previous['destination_scope']??'');
        if ($scope==='existing') $scope=$previous['destination_scope']??'existing';
        if (!array_key_exists('recipient_name', $input)) {
            $out['recipient_name'] = $previous['recipient_name'] ?? ($scope === 'domestic' ? '工作人员' : '');
        }
        $addressEdited = $previous && $scope === 'existing' && $previous['address'] !== $out['address'];
        if ($out['postal_code'] === '' && ($scope === 'domestic' || $addressEdited)) {
            $out['postal_code'] = postmark_address_postcode($out['address'])['postal_code'];
        }
    }
    if($out['notification_email']!==''&&!filter_var($out['notification_email'],FILTER_VALIDATE_EMAIL))throw new InvalidArgumentException('通知邮箱格式无效。');
    foreach(['postmark_date','sent_date','delivered_date','returned_date'] as $key)$out[$key]=postmark_date($input[$key]??null);
    if($kind==='postmark'&&$out['delivered_date']!==null)throw new InvalidArgumentException('求戳信不使用对方扫码签收，请登记自己的回收日期。');
    if($kind==='postcard'&&($out['returned_date']!==null||$out['postmark_date']!==null||$out['requested_postmark']!==''))throw new InvalidArgumentException('明信片不使用求戳或回收字段。');
    foreach(['sent_date','delivered_date','returned_date'] as $key)if($out[$key]!==null&&$out[$key]>date('Y-m-d'))throw new InvalidArgumentException('实际寄送、签收或回收日期不能晚于今天。');
    if(($out['delivered_date']||$out['returned_date'])&&!$out['sent_date'])throw new InvalidArgumentException('请先填写寄出日期。');
    foreach(['delivered_date','returned_date'] as $key)if($out[$key]&&$out[$key]<$out['sent_date'])throw new InvalidArgumentException('签收和回收日期不能早于寄出日期。');
    if($out['returned_date']&&$out['delivered_date']&&$out['returned_date']<$out['delivered_date'])throw new InvalidArgumentException('回收日期不能早于对方签收日期。');
    if($out['sent_date']&&$out['address']==='')throw new InvalidArgumentException('寄出前请填写收件地址。');
    return $out;
}
function postmark_insert(PDO $pdo,array $data,?string $no=null): int {
    $no??=($data['record_kind']==='postcard'?'PC-':'PM-').date('Ymd').'-'.strtoupper(bin2hex(random_bytes(4)));
    $data=['letter_no'=>$no]+$data+['visitor_message'=>'','public_token'=>bin2hex(random_bytes(16))];
    $pdo->prepare('INSERT INTO postmark_letters('.implode(',',array_keys($data)).') VALUES('.implode(',',array_fill(0,count($data),'?')).')')->execute(array_values($data));
    return (int)$pdo->lastInsertId();
}

function postmark_save_destination(PDO $pdo,int $id,array $input,?array $old): void {
    $scope=$input['destination_scope']??($old['destination_scope']??($old?'existing':'domestic'));
    if (!in_array($scope,['domestic','international','existing'],true)) throw new InvalidArgumentException('寄递范围无效。');
    if ($scope==='existing') return;
    $country=$scope==='international'?($input['destination_country']??$old['destination_country']??''):'中国大陆';
    if (!is_string($country)||mb_strlen($country)>100) throw new InvalidArgumentException('国家或地区过长。');
    $pdo->prepare('INSERT INTO postmark_destinations(letter_id,scope,country) VALUES(?,?,?) ON DUPLICATE KEY UPDATE scope=VALUES(scope),country=VALUES(country)')->execute([$id,$scope,trim($country)]);
}

function postmark_shape(array $row): array {
    $row['id']=(int)$row['id'];$row['revision']=(int)$row['revision'];
    $row['status']=$row['returned_date']?'returned':($row['delivered_date']?'delivered':($row['sent_date']?'sent':'pending'));
    if(isset($row['unit_count'])){$row['unit_count']=(int)$row['unit_count'];$row['unreceived_count']=(int)$row['unreceived_count'];$row['missing_count']=(int)($row['missing_count']??0);}
    if(!empty($GLOBALS['platform_tenant']['id']))$row['tenant_id']=$GLOBALS['platform_tenant']['id'];return $row;
}
function postmark_get(PDO $pdo,int $id,bool $lock=false): array {
    $s=$pdo->prepare('SELECT l.*,d.scope AS destination_scope,d.country AS destination_country FROM postmark_letters l LEFT JOIN postmark_destinations d ON d.letter_id=l.id WHERE l.id=?'.($lock?' FOR UPDATE':''));$s->execute([$id]);$row=$s->fetch();if(!$row)throw new InvalidArgumentException('求戳信记录不存在。');return postmark_shape($row);
}
function postmark_missing_sql(): string {
    return "SELECT 1 FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id WHERE u.letter_id=l.id AND i.mailing_mode='enclosed' AND (u.origin_status='lost' OR (u.origin_status='pending' AND EXISTS(SELECT 1 FROM postmark_pool_plans p WHERE p.letter_id=l.id AND p.inventory_closed=1)))";
}
function postmark_list_sql(): string {
    $missing=str_replace('SELECT 1 FROM postmark_units','SELECT COUNT(*) FROM postmark_units',postmark_missing_sql());
    return "SELECT l.*,d.scope AS destination_scope,d.country AS destination_country,n.status AS notification_status,n.last_error AS notification_error,n.language AS notification_language,n.sent_at AS notification_sent_at,(SELECT COUNT(*) FROM postmark_units u WHERE u.letter_id=l.id) AS unit_count,(SELECT COUNT(*) FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id WHERE u.letter_id=l.id AND i.mailing_mode='enclosed' AND u.origin_status<>'received') AS unreceived_count,($missing) AS missing_count FROM postmark_letters l LEFT JOIN postmark_destinations d ON d.letter_id=l.id LEFT JOIN postmark_notifications n ON n.letter_id=l.id";
}
function postmark_list(PDO $pdo,string $kind=''): array {
    $s=$pdo->prepare(postmark_list_sql().($kind!==''?' WHERE l.record_kind=?':'').' ORDER BY l.created_at DESC,l.id DESC');$s->execute($kind!==''?[$kind]:[]);return array_map('postmark_shape',$s->fetchAll());
}
function postmark_page(PDO $pdo,array $query,string $kind): array {
    $numbers=[];
    foreach(['page'=>[1,1000000],'page_size'=>[25,100]] as $key=>[$default,$max]){
        $value=$query[$key]??(string)$default;
        if(!is_string($value)||!preg_match('/^[1-9][0-9]*$/D',$value)||strlen($value)>7||(int)$value>$max)throw new InvalidArgumentException('分页参数无效。');
        $numbers[$key]=(int)$value;
    }
    $q=$query['q']??'';$status=$query['status']??'';
    if(!is_string($q)||mb_strlen($q)>200||str_contains($q,"\0"))throw new InvalidArgumentException('搜索内容最多 200 字。');$q=trim($q);
    $states=['pending'=>'l.sent_date IS NULL AND l.returned_date IS NULL AND l.delivered_date IS NULL','sent'=>'l.sent_date IS NOT NULL AND l.returned_date IS NULL AND l.delivered_date IS NULL','returned'=>'l.returned_date IS NOT NULL','delivered'=>'l.delivered_date IS NOT NULL AND l.returned_date IS NULL','missing'=>'EXISTS('.postmark_missing_sql().')'];
    if(!is_string($status)||($status!==''&&!isset($states[$status])))throw new InvalidArgumentException('状态筛选无效。');
    $where=[];$params=[];
    if($kind!==''){$where[]='l.record_kind=?';$params[]=$kind;}
    if($status!=='')$where[]=$states[$status];
    if($q!==''){
        $match='%'.strtr($q,['!'=>'!!','%'=>'!%','_'=>'!_']).'%';$fields=['letter_no','institution_name','recipient_name','requested_postmark','postcard_subject','tracking_number','return_tracking_number'];
        $where[]='('.implode(' OR ',array_map(fn($field)=>"l.$field LIKE ? ESCAPE '!'",$fields)).')';$params=array_merge($params,array_fill(0,count($fields),$match));
    }
    $filter=$where?' WHERE '.implode(' AND ',$where):'';
    // Count and rows share a snapshot, so a concurrent delete cannot leave a phantom page.
    $pdo->beginTransaction();try{
        $s=$pdo->prepare('SELECT COUNT(*) FROM postmark_letters l'.$filter);$s->execute($params);$total=(int)$s->fetchColumn();
        $size=$numbers['page_size'];$pages=max(1,(int)ceil($total/$size));$page=min($numbers['page'],$pages);$offset=($page-1)*$size;
        $s=$pdo->prepare(postmark_list_sql().$filter.' ORDER BY l.created_at DESC,l.id DESC LIMIT '.$size.' OFFSET '.$offset);$s->execute($params);$rows=array_map('postmark_shape',$s->fetchAll());$pdo->commit();
        return ['rows'=>$rows,'page'=>$page,'page_size'=>$size,'total'=>$total,'pages'=>$pages];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function postmark_print_shape(array $row): array {
    if($row['record_kind']==='postmark'){$row['notification_email']='';$row['notification_status']='none';}
    $row['notification_status']=$row['notification_status']??($row['notification_email']!==''?'draft':'none');
    return $row+['record_no'=>$row['letter_no'],'call_sign'=>$row['institution_name'],'received_date'=>$row['delivered_date'],'incoming_card_received'=>(int)(bool)$row['returned_date'],'incoming_received_at'=>$row['returned_date'],'notification_error'=>''];
}
