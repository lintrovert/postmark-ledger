<?php
declare(strict_types=1);
require_once __DIR__.'/postmark.php';

function postmark_print_text(array $query,string $key,int $max=200): string {
    $value=$query[$key]??'';
    if(!is_string($value)||mb_strlen($value)>$max||str_contains($value,"\0"))throw new InvalidArgumentException('打印查询参数无效。');
    return trim($value);
}
function postmark_print_filter(array $query): array {
    $q=postmark_print_text($query,'q');$kind=postmark_print_text($query,'kind',20);$status=postmark_print_text($query,'status',20);
    $incoming=postmark_print_text($query,'incoming',1);$sort=postmark_print_text($query,'sort',20)?:'created_desc';
    $from=postmark_date(postmark_print_text($query,'from',10));$to=postmark_date(postmark_print_text($query,'to',10));
    if($from&&$to&&$from>$to)throw new InvalidArgumentException('起始日期不能晚于截止日期。');
    if(!in_array($kind,['','postmark','postcard'],true)||!in_array($status,['','pending','sent','delivered','returned'],true)||!in_array($incoming,['','0','1'],true))throw new InvalidArgumentException('打印筛选条件无效。');
    $orders=['created_desc'=>'l.created_at DESC,l.id DESC','sent_desc'=>'l.sent_date IS NULL,l.sent_date DESC,l.id DESC','sent_asc'=>'l.sent_date IS NULL,l.sent_date ASC,l.id ASC','call_asc'=>'l.institution_name ASC,l.id ASC'];
    if(!isset($orders[$sort]))throw new InvalidArgumentException('排序方式无效。');
    $ids=[];$raw=postmark_print_text($query,'ids',2100);
    if(array_key_exists('ids',$query)){
        if(!preg_match('/^[1-9][0-9]*(,[1-9][0-9]*)*$/D',$raw))throw new InvalidArgumentException('记录编号无效。');
        foreach(explode(',',$raw) as $id){$number=filter_var($id,FILTER_VALIDATE_INT);if(!$number||$number<1||isset($ids[$number]))throw new InvalidArgumentException('记录编号无效或重复。');$ids[$number]=$number;}
        if(count($ids)>100)throw new InvalidArgumentException('每次最多选择 100 条记录。');
    }
    $where=[];$params=[];
    if($ids){$where[]='l.id IN ('.implode(',',array_fill(0,count($ids),'?')).')';$params=array_values($ids);}
    if($kind!==''){$where[]='l.record_kind=?';$params[]=$kind;}
    if($from){$where[]='l.sent_date>=?';$params[]=$from;}if($to){$where[]='l.sent_date<=?';$params[]=$to;}
    if($incoming!=='')$where[]='l.returned_date IS '.($incoming==='1'?'NOT ':'').'NULL';
    if($q!==''){
        $fields=['letter_no','institution_name','recipient_name','requested_postmark','postcard_subject','tracking_number','return_tracking_number'];
        $where[]='('.implode(' OR ',array_map(fn($f)=>"l.$f LIKE ? ESCAPE '!'",$fields)).')';
        $params=array_merge($params,array_fill(0,count($fields),'%'.strtr($q,['!'=>'!!','%'=>'!%','_'=>'!_']).'%'));
    }
    $base=$where?' WHERE '.implode(' AND ',$where):'';
    $state="CASE WHEN l.returned_date IS NOT NULL THEN 'returned' WHEN l.delivered_date IS NOT NULL THEN 'delivered' WHEN l.sent_date IS NOT NULL THEN 'sent' ELSE 'pending' END";
    if($status!==''){$where[]="($state)=?";$params[]=$status;}
    return ['filter'=>$where?' WHERE '.implode(' AND ',$where):'','base'=>$base,'params'=>$params,'base_params'=>$status!==''?array_slice($params,0,-1):$params,'state'=>$state,'order'=>$orders[$sort],'ids'=>array_values($ids)];
}
function postmark_print_page(PDO $pdo,array $query): array {
    $parts=postmark_print_filter($query);$numbers=[];
    foreach(['page'=>[1,1000000],'page_size'=>[25,100]] as $key=>[$default,$max]){
        $value=$query[$key]??(string)$default;
        if(!is_string($value)||!preg_match('/^[1-9][0-9]*$/D',$value)||strlen($value)>7||(int)$value>$max)throw new InvalidArgumentException('分页参数无效。');
        $numbers[$key]=(int)$value;
    }
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');$pdo->beginTransaction();
    try{
        $s=$pdo->prepare('SELECT COUNT(*) FROM postmark_letters l'.$parts['filter']);$s->execute($parts['params']);$total=(int)$s->fetchColumn();
        if($parts['ids']&&$total!==count($parts['ids']))throw new PostmarkConflict('部分记录已删除或不可读取，请刷新后重新选择。');
        $size=$parts['ids']?100:$numbers['page_size'];$pages=max(1,(int)ceil($total/$size));$page=min($numbers['page'],$pages);
        $counts=['all'=>0,'pending'=>0,'sent'=>0,'returned'=>0,'delivered'=>0];
        $s=$pdo->prepare('SELECT '.$parts['state'].' AS flow,COUNT(*) AS quantity FROM postmark_letters l'.$parts['base'].' GROUP BY flow');$s->execute($parts['base_params']);
        foreach($s->fetchAll() as $row){$counts[$row['flow']]=(int)$row['quantity'];$counts['all']+=(int)$row['quantity'];}
        $s=$pdo->prepare(postmark_list_sql().$parts['filter'].' ORDER BY '.$parts['order'].' LIMIT '.$size.' OFFSET '.(($page-1)*$size));$s->execute($parts['params']);
        $cards=array_map(fn($row)=>postmark_print_shape(postmark_shape($row)),$s->fetchAll());
        if($parts['ids']){$indexed=array_column($cards,null,'id');$cards=array_map(fn($id)=>$indexed[$id],$parts['ids']);}
        $pdo->commit();return ['cards'=>$cards,'page'=>$page,'page_size'=>$size,'pages'=>$pages,'total'=>$total,'counts'=>$counts];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
function postmark_csv_cell($value): string {
    $text=(string)($value??'');
    if(preg_match('/^[\s\x{FEFF}]*[=+\-@]|^[\t\r\n]/u',$text))$text="'".$text;
    return '"'.str_replace('"','""',$text).'"';
}
function postmark_csv_line(array $values): string {return implode(',',array_map('postmark_csv_cell',$values))."\r\n";}
function postmark_print_export(PDO $pdo,array $query): void {
    $parts=postmark_print_filter($query);$file=tmpfile();if(!$file)throw new RuntimeException('Export buffer unavailable');
    $buffered=$pdo->getAttribute(PDO::MYSQL_ATTR_USE_BUFFERED_QUERY);$s=null;
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');$pdo->beginTransaction();
    try{
        $count=$pdo->prepare('SELECT COUNT(*) FROM postmark_letters l'.$parts['filter']);$count->execute($parts['params']);$total=(int)$count->fetchColumn();$count->closeCursor();
        if(!$total)throw new InvalidArgumentException('没有可导出的记录。');
        if($parts['ids']&&$total!==count($parts['ids']))throw new PostmarkConflict('部分记录已删除或不可读取，请刷新后重新选择。');
        fwrite($file,"\xEF\xBB\xBF".postmark_csv_line(['编号','类别','邮局 / 收件人','邮戳 / 主题','状态','寄出日期','签收日期','回收日期','邮政编码','收件地址','回邮地址','寄出单号','回邮单号','通知邮箱','留言','备注','生成时间']));
        $pdo->setAttribute(PDO::MYSQL_ATTR_USE_BUFFERED_QUERY,false);
        $s=$pdo->prepare('SELECT l.* FROM postmark_letters l'.$parts['filter'].' ORDER BY '.$parts['order']);$s->execute($parts['params']);
        while($row=$s->fetch(PDO::FETCH_ASSOC)){
            $r=postmark_print_shape(postmark_shape($row));
            $line=postmark_csv_line([$r['letter_no'],$r['record_kind']==='postcard'?'明信片':'求戳信',$r['institution_name'],$r['requested_postmark']?:$r['postcard_subject'],['pending'=>'待寄出','sent'=>'寄出在途','delivered'=>'已签收','returned'=>'已回收'][$r['status']],$r['sent_date'],$r['delivered_date'],$r['returned_date'],$r['postal_code'],$r['address'],$r['return_address'],$r['tracking_number'],$r['return_tracking_number'],$r['notification_email'],$r['visitor_message'],$r['notes'],$r['created_at']]);
            if(fwrite($file,$line)!==strlen($line))throw new RuntimeException('Export write failed');
        }
        $s->closeCursor();$pdo->commit();rewind($file);
        header('Content-Type: text/csv; charset=utf-8');header('Content-Disposition: attachment; filename="Postmark-'.date('Ymd').'-'.$total.'.csv"');header('X-Export-Count: '.$total);
        fpassthru($file);
    }finally{if($s)$s->closeCursor();$pdo->setAttribute(PDO::MYSQL_ATTR_USE_BUFFERED_QUERY,$buffered);if($pdo->inTransaction())$pdo->rollBack();fclose($file);}
}
