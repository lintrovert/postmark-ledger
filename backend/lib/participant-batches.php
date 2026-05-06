<?php
declare(strict_types=1);

// Read the same participant-only snapshots as the letter view. Older snapshots already
// contain batch_no on each packed unit. The organizer is part of the batch identity.
function participant_batches(PDO $pdo,string $identity,array $query): array {
    $numbers=participant_page_numbers($query);
    $sql=<<<'SQL'
WITH RECURSIVE sources AS (
    SELECT owner,letter_id,JSON_EXTRACT(payload,'$.units') AS units
    FROM postmark_pool_shares WHERE participant_id=?
      AND JSON_SEARCH(payload,'one','%',NULL,'$.units[*].batch_no') IS NOT NULL
), positions(n) AS (
    SELECT 0 UNION ALL SELECT n+1 FROM positions WHERE n+1 < (SELECT MAX(JSON_LENGTH(units)) FROM sources)
), packed AS (
    SELECT owner,letter_id,JSON_EXTRACT(units,CONCAT('$[',n,']')) AS unit
    FROM sources JOIN positions ON n<JSON_LENGTH(units)
), batches AS (
    SELECT owner,JSON_UNQUOTE(JSON_EXTRACT(unit,'$.batch_no')) AS batch_no,
           COUNT(*) AS unit_count,COUNT(DISTINCT letter_id) AS source_count,
           SUM(JSON_UNQUOTE(JSON_EXTRACT(unit,'$.state'))='delivered') AS received_count,
           MAX(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(unit,'$.dispatch_date')),'null')) AS dispatch_date,
           MAX(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(unit,'$.tracking_number')),'null')) AS tracking_number
    FROM packed WHERE JSON_TYPE(JSON_EXTRACT(unit,'$.batch_no'))='STRING'
    GROUP BY owner,batch_no
)
SQL;
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');
    $pdo->beginTransaction();
    try{
        $size=$numbers['page_size'];
        $page=$numbers['page'];
        $read=function(int $page)use($pdo,$sql,$size,$identity):array{
            $order=' ORDER BY dispatch_date DESC,batch_no DESC,owner';
            $s=$pdo->prepare($sql.' SELECT batches.*,COUNT(*) OVER() AS total FROM batches'.$order.' LIMIT '.$size.' OFFSET '.(($page-1)*$size));
            $s->execute([$identity]);return $s->fetchAll();
        };
        $rows=$read($page);
        $total=(int)($rows[0]['total']??0);
        if(!$rows && $page>1){
            $count=$pdo->prepare($sql.' SELECT COUNT(*) FROM batches');$count->execute([$identity]);
            $total=(int)$count->fetchColumn();$page=max(1,(int)ceil($total/$size));
            if($total)$rows=$read($page);
        }
        foreach($rows as &$row){
            unset($row['total']);
            foreach(['unit_count','received_count','source_count'] as $field)$row[$field]=(int)$row[$field];
        }
        $pdo->commit();
        return ['rows'=>$rows,'total'=>$total,'page'=>$page,'pages'=>max(1,(int)ceil($total/$size))];
    }catch(Throwable $error){if($pdo->inTransaction())$pdo->rollBack();throw $error;}
}

function participant_batch_units(PDO $pdo,string $identity,array $query): array {
    $owner=participant_query_text($query,'owner',32);
    $batch=participant_query_text($query,'batch_no',64);
    if(($owner!=='root'&&!preg_match('/^[a-f0-9]{32}$/D',$owner))||$batch==='')throw new InvalidArgumentException('请选择有效的寄回批次。');
    $s=$pdo->prepare("SELECT letter_id,JSON_UNQUOTE(JSON_EXTRACT(payload,'$.letter_no')) AS letter_no,
        JSON_EXTRACT(payload,'$.units') AS units FROM postmark_pool_shares
        WHERE participant_id=? AND owner=? AND JSON_SEARCH(payload,'one',?,'!','$.units[*].batch_no') IS NOT NULL ORDER BY letter_id");
    $s->execute([$identity,$owner,strtr($batch,['!'=>'!!','%'=>'!%','_'=>'!_'])]);
    $units=[];
    foreach($s as $source){
        foreach(json_decode($source['units'],true,32,JSON_THROW_ON_ERROR) as $unit){
            if(($unit['batch_no']??null)!==$batch)continue;
            $units[]=['letter_no'=>$source['letter_no'],'unit_id'=>(int)$unit['unit_id'],'code'=>$unit['code'],'name'=>$unit['name']??'','state'=>$unit['state']];
        }
    }
    if(!$units)throw new InvalidArgumentException('没有此寄回批次。');
    return ['units'=>$units];
}
