<?php
// Synthetic projections in the disposable test database; no real participant records.
$pdo->exec('USE `'.$name.'`');$participant=$pdo->query("SELECT id FROM postmark_pool_identities WHERE email='alice@example.test'")->fetchColumn();
$otherOwner=bin2hex(random_bytes(16));$projectionIds=[];
$insertShare=$pdo->prepare("INSERT INTO postmark_pool_shares(owner,letter_id,participant_id,payload,updated_at) VALUES(?,?,?,?,'2002-01-01 00:00:00')");
for($i=1;$i<=13;$i++){
    $id=9000000+$i;$projectionIds[]=$id;
    $projection=['letter_no'=>'PARTPAGE-'.$i,'requested_postmark'=>$i===1?'PARTPAGE-%_':'分页邮戳','sent_date'=>null,'returned_date'=>null,'expected_send_date'=>null,'revision'=>7,'display_name'=>'Alice','email'=>'alice@example.test','return_address'=>'自己的测试回信地址','can_edit_address'=>true,'can_edit_quantity'=>false,'items'=>[['item_id'=>1,'name'=>'戳卡','quantity'=>2]],'units'=>[['unit_id'=>$i*2,'code'=>'CODE-PARTPAGE-'.$i,'state'=>$i<=6?'missing':'sent'],['unit_id'=>$i*2+1,'code'=>'CODE-SECOND-'.$i,'state'=>'delivered']]];
    $insertShare->execute(['root',$id,$participant,json_encode($projection,JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR)]);
}
$projection['letter_no']='PARTPAGE-COLLISION';$insertShare->execute([$otherOwner,$projectionIds[12],$participant,json_encode($projection,JSON_THROW_ON_ERROR)]);
$path='my-pool.php?q=PARTPAGE';$p1=fixture_data($path,null,$aliceToken);$p2=fixture_data($path.'&page=2',null,$aliceToken);$p3=fixture_data($path.'&page=3',null,$aliceToken);
check($p1['total']===14&&$p1['unit_total']===28&&$p1['pages']===3&&count($p1['rows'])===5&&count($p3['rows'])===4,'participant list is bounded with full matching letter and unit counts');
$all=array_merge($p1['rows'],$p2['rows'],$p3['rows']);$keys=array_map(fn($r)=>$r['owner'].':'.$r['letter_id'],$all);
check(count(array_unique($keys))===14&&$keys[0]===$otherOwner.':'.$projectionIds[12]&&$keys[1]==='root:'.$projectionIds[12],'stable page order distinguishes identical letter IDs from different organizers');
check(!array_intersect_key($all[0],array_flip(['units','items','return_address','email'])),'participant list contains summaries only');
check($all[0]['unit_count']===2&&$all[0]['sent_count']===1&&$all[0]['delivered_count']===1&&$all[0]['can_edit_address']===true&&$all[0]['can_edit_quantity']===false,'summary counts and edit flags retain types');
check(fixture_data($path.'&state=missing',null,$aliceToken)['total']===6,'participant state filter matches sources containing that state');
check(fixture_data($path.'&state=delivered',null,$aliceToken)['total']===14,'participant state filter includes each matching source once');
check(fixture_data('my-pool.php?q=PARTPAGE-%25',null,$aliceToken)['total']===1,'participant percent is literal');
check(fixture_data('my-pool.php?q=PARTPAGE-_%',null,$aliceToken)['total']===0,'participant wildcard search does not expand');
check(fixture_data('my-pool.php?q=CODE-SECOND-13',null,$aliceToken)['total']===2,'participant search includes own physical codes across organizers');
check(fixture_data('my-pool.php?q='.urlencode("%' OR 1=1 --"),null,$aliceToken)['total']===0,'participant search cannot alter SQL');
$detail=fixture_data('my-pool.php?view=detail&owner='.$otherOwner.'&letter_id='.$projectionIds[12],null,$aliceToken)['rows'][0];
check($detail['owner']===$otherOwner&&$detail['letter_no']==='PARTPAGE-COLLISION'&&count($detail['units'])===2&&$detail['return_address']==='自己的测试回信地址','off-page detail uses owner plus letter ID and returns only that projection');
check(call_api('my-pool.php?view=detail&owner=root&letter_id='.$projectionIds[0],null,$memberToken)[0]===403,'unverified user cannot expand participant details');
$otherVerified=fixture_verified_member('pageotherfixture','pageother@example.test');
check(fixture_data($path,null,$otherVerified)['rows']===[],'different verified identity cannot see participant projections');
check(call_api('my-pool.php?view=detail&owner=root&letter_id='.$projectionIds[0],null,$otherVerified)[0]===422,'different verified identity cannot guess participant detail IDs');
check(call_api($path)[0]===401,'participant list requires authentication');
foreach(['page=0','page[]=1','page=1000001','page_size=21','state=unknown','q[]=x','q='.str_repeat('x',201),'view=unknown','view[]=detail','view=detail&owner=../root&letter_id=1','view=detail&owner=root&letter_id[]=1','view=detail&owner=root&letter_id=-1'] as $bad)check(call_api('my-pool.php?'.$bad,null,$aliceToken)[0]===422,'invalid participant query rejected '.$bad);
$pdo->prepare('DELETE FROM postmark_pool_shares WHERE participant_id=? AND owner=? AND letter_id IN (?,?,?,?)')->execute([$participant,'root',...array_slice($projectionIds,0,4)]);
$last=fixture_data($path.'&page=3',null,$aliceToken);check($last['page']===2&&$last['total']===10&&count($last['rows'])===5,'participant list clamps after last page disappears');
$detailPath='my-pool.php?view=detail&owner=root&letter_id='.$projectionIds[12];
$update=$pdo->prepare('UPDATE postmark_pool_shares SET payload=? WHERE owner=? AND letter_id=? AND participant_id=?');
foreach([1000,26,0] as $length){
    $projection['units']=[];
    for($n=1;$n<=$length;$n++)$projection['units'][]=['unit_id'=>$n,'code'=>'DETAIL-'.$n,'state'=>$n%2?'sent':'missing'];
    $update->execute([json_encode($projection,JSON_THROW_ON_ERROR),'root',$projectionIds[12],$participant]);
    $first=fixture_data($detailPath,null,$aliceToken)['rows'][0];
    $lastUnitPage=fixture_data($detailPath.'&unit_page=999',null,$aliceToken)['rows'][0];
    $pages=max(1,(int)ceil($length/25));
    check($first['unit_count']===$length&&$first['missing_count']===intdiv($length,2)&&count($first['units'])===min(25,$length),'whole-letter unit counts with bounded rows');
    check($lastUnitPage['unit_page']===$pages&&$lastUnitPage['unit_pages']===$pages&&array_column($lastUnitPage['units'],'unit_id')===($length?range(($pages-1)*25+1,$length):[]),'clamped detail preserves unit order including empty and singleton pages');
}
check(call_api($detailPath.'&unit_page[]=1',null,$aliceToken)[0]===422,'invalid unit page rejected');
check(call_api($detailPath.'&unit_page=2',null,$otherVerified)[0]===422,'later unit pages enforce participant identity');
$projection['units']=[];
for($n=1;$n<=40;$n++)$projection['units'][]=['unit_id'=>$n,'code'=>'BOX-'.$n,'state'=>'sent','name'=>'纪念 / 戳卡','batch_no'=>'RT-OLD-1','dispatch_date'=>'2003-01-01','tracking_number'=>'fixture-1'];
$update->execute([json_encode($projection,JSON_THROW_ON_ERROR),'root',$projectionIds[12],$participant]);
$projection['units']=array_slice($projection['units'],0,6);
foreach($projection['units'] as $n=>&$unit)$unit['batch_no']='RT-OLD-'.($n+1);
unset($unit);
$update->execute([json_encode($projection,JSON_THROW_ON_ERROR),$otherOwner,$projectionIds[12],$participant]);
$sameBatch='my-pool.php?view=batch_detail&batch_no=RT-OLD-1&owner=';
check(count(fixture_data($sameBatch.'root',null,$aliceToken)['units'])===40 && count(fixture_data($sameBatch.$otherOwner,null,$aliceToken)['units'])===1,'old snapshots retain complete batches and separate identical organizer batch numbers');
check(fixture_data('my-pool.php?view=batches&page_size=1&page=999',null,$aliceToken)['page']>=7,'participant batch pagination counts batches across organizers before paging');
check(call_api($sameBatch.'root',null,$otherVerified)[0]===422 && fixture_data('my-pool.php?view=batches',null,$otherVerified)['total']===0,'verified participant cannot inspect another identity’s parcels');
