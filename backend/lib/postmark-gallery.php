<?php
declare(strict_types=1);

function postmark_gallery_page(PDO $pdo,array $query): array {
    $numbers=[];
    foreach(['page'=>[1,1000000],'page_size'=>[24,96]] as $key=>[$default,$max]){
        $value=$query[$key]??(string)$default;
        if(!is_string($value)||!preg_match('/^[1-9][0-9]*$/D',$value)||strlen($value)>7||(int)$value>$max)throw new InvalidArgumentException('分页参数无效。');
        $numbers[$key]=(int)$value;
    }
    $kind=$query['kind']??'';$q=$query['q']??'';
    if(!is_string($kind)||!in_array($kind,['','postmark','postcard'],true))throw new InvalidArgumentException('记录类型无效。');
    if(!is_string($q)||mb_strlen($q)>200||str_contains($q,"\0"))throw new InvalidArgumentException('搜索内容最多 200 字。');$q=trim($q);
    $where=['EXISTS(SELECT 1 FROM postmark_images i WHERE i.letter_id=l.id)'];$params=[];
    if($kind!==''){$where[]='l.record_kind=?';$params[]=$kind;}
    if($q!==''){
        $match='%'.strtr($q,['!'=>'!!','%'=>'!%','_'=>'!_']).'%';
        $where[]="(l.institution_name LIKE ? ESCAPE '!' OR l.letter_no LIKE ? ESCAPE '!' OR l.requested_postmark LIKE ? ESCAPE '!' OR l.postcard_subject LIKE ? ESCAPE '!')";
        $params=array_merge($params,array_fill(0,4,$match));
    }
    $filter=' WHERE '.implode(' AND ',$where);
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');$pdo->beginTransaction();
    try{
        $s=$pdo->prepare('SELECT COUNT(*) FROM postmark_letters l'.$filter);$s->execute($params);$total=(int)$s->fetchColumn();
        $size=$numbers['page_size'];$pages=max(1,(int)ceil($total/$size));$page=min($numbers['page'],$pages);$offset=($page-1)*$size;
        // Only metadata for this page is read; images and thumbnails have separate authenticated requests.
        $s=$pdo->prepare('SELECT l.id,l.letter_no,l.record_kind,l.institution_name,l.requested_postmark,l.postcard_subject,l.returned_date,l.delivered_date,l.created_at,(SELECT MIN(i.id) FROM postmark_images i WHERE i.letter_id=l.id) AS image_id,(SELECT COUNT(*) FROM postmark_images i WHERE i.letter_id=l.id) AS image_count FROM postmark_letters l'.$filter.' ORDER BY COALESCE(l.returned_date,l.delivered_date,DATE(l.created_at)) DESC,l.id DESC LIMIT '.$size.' OFFSET '.$offset);
        $s->execute($params);$rows=$s->fetchAll();foreach($rows as &$row){foreach(['id','image_id','image_count'] as $field)$row[$field]=(int)$row[$field];}unset($row);
        $pdo->commit();return ['rows'=>$rows,'page'=>$page,'page_size'=>$size,'pages'=>$pages,'total'=>$total];
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
