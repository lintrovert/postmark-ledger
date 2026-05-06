<?php
declare(strict_types=1);
require_once __DIR__.'/dispatch.php';

function dispatch_query_text(array $query,string $key,int $max): string {
    $value=$query[$key]??'';
    if(!is_string($value)||mb_strlen($value)>$max||str_contains($value,"\0"))throw new InvalidArgumentException('查询参数无效。');
    return trim($value);
}
function dispatch_page_numbers(array $query,int $default,int $max): array {
    $result=[];
    foreach(['page'=>[1,1000000],'page_size'=>[$default,$max]] as $key=>[$fallback,$limit]){
        $value=$query[$key]??(string)$fallback;
        if(!is_string($value)||!preg_match('/^[1-9][0-9]*$/D',$value)||strlen($value)>7||(int)$value>$limit)throw new InvalidArgumentException('分页参数无效。');
        $result[$key]=(int)$value;
    }
    return $result;
}
function dispatch_page_meta(array $numbers,int $total): array {
    $pages=max(1,(int)ceil($total/$numbers['page_size']));
    return ['page'=>min($numbers['page'],$pages),'page_size'=>$numbers['page_size'],'pages'=>$pages,'total'=>$total];
}
function dispatch_query(PDO $pdo,array $query): array {
    $view=dispatch_query_text($query,'view',20)?:'list';
    $participant=dispatch_query_text($query,'participant',32);
    if($participant!==''&&!preg_match('/^[a-f0-9]{32}$/D',$participant))throw new InvalidArgumentException('参与人编号无效。');
    if(in_array($view,['users','ready_users','batch_users'],true)){
        $numbers=dispatch_page_numbers($query,25,25);
        $search=dispatch_query_text($query,'q',200);
        $from=' FROM postmark_pool_members m WHERE EXISTS(SELECT 1 FROM postmark_units u WHERE u.member_id=m.id)';
        $columns='';
        if($view==='ready_users'){
            $from=dispatch_from_sql()." WHERE ".dispatch_state_sql()."='ready'";
            $columns=',COUNT(*) AS ready_count,COUNT(DISTINCT u.letter_id) AS source_letters';
        }
        if($view==='batch_users'){
            $from=' FROM postmark_dispatch_batches m WHERE 1=1';
            $columns=",COUNT(*) AS batch_count,SUM(m.status='draft') AS draft_count";
        }
        $params=[];
        if($search!==''){
            $pattern='%'.strtr($search,['!'=>'!!','%'=>'!%','_'=>'!_']).'%';
            $alias=$view==='batch_users'?'candidate':'m';
            $match="($alias.display_name LIKE ? ESCAPE '!' OR $alias.email LIKE ? ESCAPE '!' OR CONCAT('P-',$alias.participant_id) LIKE ? ESCAPE '!')";
            // Batch names are snapshots. A match on an older name still opens the person's complete history.
            $from.=$view==='batch_users'?" AND m.participant_id IN (SELECT candidate.participant_id FROM postmark_dispatch_batches candidate WHERE $match)":" AND $match";
            $params=[$pattern,$pattern,$pattern];
        }
        $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');
        $pdo->beginTransaction();
        try{
            $count=$pdo->prepare('SELECT COUNT(DISTINCT m.participant_id)'.$from);
            $count->execute($params);
            $meta=dispatch_page_meta($numbers,(int)$count->fetchColumn());
            $offset=($meta['page']-1)*$meta['page_size'];
            $list=$pdo->prepare('SELECT m.participant_id,MIN(m.display_name) AS display_name,MIN(m.email) AS email'.$columns.$from.' GROUP BY m.participant_id ORDER BY email,m.participant_id LIMIT '.$meta['page_size'].' OFFSET '.$offset);
            $list->execute($params);
            $rows=$list->fetchAll();
            if($view==='ready_users')foreach($rows as &$row){
                $row['ready_count']=(int)$row['ready_count'];
                $row['source_letters']=(int)$row['source_letters'];
            }
            if($view==='batch_users')foreach($rows as &$row){
                $row['batch_count']=(int)$row['batch_count'];
                $row['draft_count']=(int)$row['draft_count'];
            }
            $pdo->commit();
            return $meta+['rows'=>$rows];
        }catch(Throwable $e){
            if($pdo->inTransaction())$pdo->rollBack();
            throw $e;
        }
    }
    if($view==='unit'){
        $token=dispatch_query_text($query,'token',32);$code=dispatch_query_text($query,'code',200);
        if(($token==='')===($code==='')||($token!==''&&!preg_match('/^[a-f0-9]{32}$/D',$token)))throw new InvalidArgumentException('请提供一个有效的单件码。');
        $rows=dispatch_rows($pdo,$token!==''?' WHERE u.public_token=? LIMIT 1':' WHERE u.code=? LIMIT 1',[$token!==''?$token:$code]);
        if(!$rows)throw new InvalidArgumentException('本账号未找到此件。');
        return $rows[0];
    }
    if($view==='ready'){
        if($participant==='')throw new InvalidArgumentException('请先选择一位参与人。');
        $rows=dispatch_rows($pdo," WHERE m.participant_id=? AND ".dispatch_state_sql()."='ready' ORDER BY u.id LIMIT 101",[$participant]);
        if(count($rows)>100 && ($query['multi']??'')==='1')return dispatch_pack_plan(dispatch_packable_units($pdo,$participant));
        if(count($rows)>100)throw new InvalidArgumentException('每批最多 100 件，请勾选或扫码分批装入。');
        return $rows;
    }
    if(!in_array($view,['list','batches'],true))throw new InvalidArgumentException('查询类型无效。');
    $numbers=dispatch_page_numbers($query,$view==='list'?25:5,$view==='list'?100:10);
    $where=[];$params=[];
    if($participant!==''){$where[]='m.participant_id=?';$params[]=$participant;}
    if($view==='list'){
        $state=dispatch_query_text($query,'state',20);$q=dispatch_query_text($query,'q',200);
        if(!in_array($state,['','waiting','missing','ready','batched','sent','direct','lost','damaged','resend'],true))throw new InvalidArgumentException('状态筛选无效。');
        if($state!==''){$where[]=dispatch_state_sql().'=?';$params[]=$state;}
        if($q!==''){
            $fields=['u.code','i.name','i.stamp_name','i.stamp_number','m.display_name','m.email','l.letter_no','b.batch_no'];
            $where[]='('.implode(' OR ',array_map(fn($f)=>$f." LIKE ? ESCAPE '!'",$fields)).')';
            $params=array_merge($params,array_fill(0,count($fields),'%'.strtr($q,['!'=>'!!','%'=>'!%','_'=>'!_']).'%'));
        }
    }else{
        $where[]='b.id IS NOT NULL';$batchToken=dispatch_query_text($query,'token',32);
        if($batchToken!==''){
            if(!preg_match('/^[a-f0-9]{32}$/D',$batchToken))throw new InvalidArgumentException('总包二维码无效。');
            $where[]='b.public_token=?';$params[]=$batchToken;
        }
    }
    $filter=$where?' WHERE '.implode(' AND ',$where):'';
    $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');$pdo->beginTransaction();
    try{
        if($view==='list'){
            $stateSql=dispatch_state_sql();
            $s=$pdo->prepare("SELECT COUNT(*) AS total,COUNT(DISTINCT u.letter_id) AS letters,COUNT(DISTINCT IF(b.status='draft',b.id,NULL)) AS batches,COALESCE(SUM(($stateSql)='missing'),0) AS missing,COALESCE(SUM(($stateSql)='ready'),0) AS ready,COALESCE(SUM(($stateSql)='sent'),0) AS sent".dispatch_from_sql().$filter);
            $s->execute($params);$counts=array_map('intval',$s->fetch());$meta=dispatch_page_meta($numbers,$counts['total']);
            $rows=dispatch_rows($pdo,$filter.' ORDER BY u.id LIMIT '.$meta['page_size'].' OFFSET '.(($meta['page']-1)*$meta['page_size']),$params);
            $result=$meta+['rows'=>$rows,'counts'=>$counts];
        }else{
            $s=$pdo->prepare('SELECT COUNT(DISTINCT b.id)'.dispatch_from_sql().$filter);$s->execute($params);$meta=dispatch_page_meta($numbers,(int)$s->fetchColumn());
            $s=$pdo->prepare('SELECT DISTINCT b.id'.dispatch_from_sql().$filter.' ORDER BY b.id DESC LIMIT '.$meta['page_size'].' OFFSET '.(($meta['page']-1)*$meta['page_size']));$s->execute($params);$ids=$s->fetchAll(PDO::FETCH_COLUMN);
            // Fetch the complete contents of each paged batch, independent of unit filters/pages.
            $rows=$ids?dispatch_rows($pdo,' WHERE b.id IN ('.implode(',',array_fill(0,count($ids),'?')).') ORDER BY b.id DESC,u.id',$ids):[];
            $result=$meta+['rows'=>$rows];
        }
        $pdo->commit();return $result;
    }catch(Throwable $e){if($pdo->inTransaction())$pdo->rollBack();throw $e;}
}
