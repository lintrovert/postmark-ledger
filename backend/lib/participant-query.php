<?php
declare(strict_types=1);
function participant_query_text(array $query,string $key,int $max): string {
    $value=$query[$key]??'';
    if(!is_string($value)||mb_strlen($value)>$max||str_contains($value,"\0"))throw new InvalidArgumentException('参与记录查询参数无效。');
    return trim($value);
}
function participant_unit_page(array $query): int {
    $value=$query['unit_page']??'1';
    if(!is_string($value)||!preg_match('/^[1-9][0-9]{0,5}$/D',$value))throw new InvalidArgumentException('实物页码无效。');
    return (int)$value;
}
function participant_detail(PDO $pdo,string $identity,string $owner,int $id,int $requestedPage=1): array {
    if(($owner!=='root'&&!preg_match('/^[a-f0-9]{32}$/D',$owner))||$id<1)throw new InvalidArgumentException('参与记录编号无效。');
    $scope=' FROM postmark_pool_shares WHERE participant_id=? AND owner=? AND letter_id=?';
    $params=[$identity,$owner,$id];
    $columns=["JSON_REMOVE(payload,'$.units') AS detail","JSON_LENGTH(payload,'$.units') AS unit_count"];
    foreach(['missing','sent','delivered'] as $state){
        $columns[]="COALESCE(JSON_LENGTH(JSON_SEARCH(payload,'all','$state',NULL,'$.units[*].state')),0) AS {$state}_count";
    }
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');
    $pdo->beginTransaction();
    try{
        $s=$pdo->prepare('SELECT '.implode(',',$columns).$scope);
        $s->execute($params);
        $summary=$s->fetch();
        if(!$summary)throw new InvalidArgumentException('没有此参与记录。');
        $row=json_decode($summary['detail'],true,32,JSON_THROW_ON_ERROR);
        unset($summary['detail']);
        $row+=array_map('intval',$summary);
        $size=25;
        $row['unit_pages']=max(1,(int)ceil($row['unit_count']/$size));
        $row['unit_page']=min($requestedPage,$row['unit_pages']);
        $row['units']=[];
        if($row['unit_count']){
            $start=($row['unit_page']-1)*$size;
            // Multiple paths return an array, including on a final page containing one unit.
            $paths=array_map(fn($n)=>"'$.units[".$n."]'",range($start,$start+$size-1));
            $units=$pdo->prepare('SELECT JSON_EXTRACT(payload,'.implode(',',$paths).')'.$scope);
            $units->execute($params);
            $row['units']=json_decode($units->fetchColumn(),true,32,JSON_THROW_ON_ERROR);
        }
        $pdo->commit();
        return ['owner'=>$owner,'letter_id'=>$id]+$row;
    }catch(Throwable $error){
        if($pdo->inTransaction())$pdo->rollBack();
        throw $error;
    }
}
function participant_page_numbers(array $query): array {
    $numbers=[];
    foreach(['page'=>[1,1000000],'page_size'=>[5,20]] as $key=>[$default,$max]){
        $value=$query[$key]??(string)$default;
        if(!is_string($value)||!preg_match('/^[1-9][0-9]*$/D',$value)||strlen($value)>7||(int)$value>$max)throw new InvalidArgumentException('分页参数无效。');
        $numbers[$key]=(int)$value;
    }
    return $numbers;
}
function participant_page(PDO $pdo,string $identity,array $query): array {
    $numbers=participant_page_numbers($query);
    $q=participant_query_text($query,'q',200);$state=participant_query_text($query,'state',20);
    if(!in_array($state,['','waiting','missing','received','batched','sent','delivered','direct','lost','damaged','resend'],true))throw new InvalidArgumentException('参与实物状态无效。');
    $where=['participant_id=?'];$params=[$identity];
    if($q!==''){
        $match='%'.strtr($q,['!'=>'!!','%'=>'!%','_'=>'!_']).'%';
        $where[]="(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.letter_no')) LIKE ? ESCAPE '!' OR JSON_UNQUOTE(JSON_EXTRACT(payload,'$.requested_postmark')) LIKE ? ESCAPE '!' OR JSON_SEARCH(payload,'one',?,'!','$.units[*].code') IS NOT NULL)";
        $params=array_merge($params,[$match,$match,$match]);
    }
    if($state!==''){$where[]="JSON_SEARCH(payload,'one',?,NULL,'$.units[*].state') IS NOT NULL";$params[]=$state;}
    $filter=' WHERE '.implode(' AND ',$where);$quantity="COALESCE(JSON_LENGTH(JSON_EXTRACT(payload,'$.units')),0)";
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');$pdo->beginTransaction();
    try{
        $s=$pdo->prepare('SELECT COUNT(*) AS total,COALESCE(SUM('.$quantity.'),0) AS unit_total FROM postmark_pool_shares'.$filter);$s->execute($params);$totals=array_map('intval',$s->fetch());
        $pages=max(1,(int)ceil($totals['total']/$numbers['page_size']));$page=min($numbers['page'],$pages);
        $fields=['owner','letter_id',$quantity.' AS unit_count'];
        foreach(['letter_no','requested_postmark','sent_date','returned_date','expected_send_date','revision','can_edit_address','can_edit_quantity'] as $field)$fields[]="NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.$field')),'null') AS $field";
        foreach(['missing','sent','delivered'] as $state)$fields[]="COALESCE(JSON_LENGTH(JSON_SEARCH(payload,'all','$state',NULL,'$.units[*].state')),0) AS {$state}_count";
        // Only summaries cross the database boundary; private addresses and unit arrays are fetched on expansion.
        $s=$pdo->prepare('SELECT '.implode(',',$fields).' FROM postmark_pool_shares'.$filter.' ORDER BY updated_at DESC,letter_id DESC,owner ASC LIMIT '.$numbers['page_size'].' OFFSET '.(($page-1)*$numbers['page_size']));$s->execute($params);$rows=$s->fetchAll();
        foreach($rows as &$row){foreach(['letter_id','revision','unit_count','missing_count','sent_count','delivered_count'] as $key)$row[$key]=(int)$row[$key];foreach(['can_edit_address','can_edit_quantity'] as $key)$row[$key]=$row[$key]==='true';}unset($row);
        $pdo->commit();return $totals+['rows'=>$rows,'page'=>$page,'pages'=>$pages,'page_size'=>$numbers['page_size']];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
