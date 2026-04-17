<?php
// Disposable smoke-test database only; no real records or mail transport.
$pdo->exec('USE `'.$name.'`');
$dispatchPeople=[bin2hex(random_bytes(16)),bin2hex(random_bytes(16))];$dispatchLetters=[];$dispatchUnits=[];
foreach($dispatchPeople as $n=>$person)$pdo->prepare('INSERT INTO postmark_pool_identities(id,email) VALUES(?,?)')->execute([$person,'dispatch-page-'.$n.'@example.test']);
foreach([32,30,101] as $group=>$quantity){
    $person=$dispatchPeople[$group===2?1:0];
    $pdo->prepare("INSERT INTO postmark_letters(letter_no,record_kind,institution_name,address,public_token,sent_date,returned_date) VALUES(?,'postmark','分页测试邮局','测试地址',?,'2000-01-01','2000-01-02')")->execute(['DISPATCH-PAGE-'.$group,bin2hex(random_bytes(16))]);$letterId=(int)$pdo->lastInsertId();$dispatchLetters[]=$letterId;
    $pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,inventory_closed) VALUES(?,1)')->execute([$letterId]);
    $pdo->prepare("INSERT INTO postmark_pool_items(letter_id,name,stamp_name,quantity) VALUES(?,'戳卡','分页戳',?)")->execute([$letterId,$quantity]);$itemId=(int)$pdo->lastInsertId();
    $pdo->prepare('INSERT INTO postmark_pool_members(letter_id,participant_id,email,display_name,return_address) VALUES(?,?,?,?,?)')->execute([$letterId,$person,'dispatch-page-'.($group===2?1:0).'@example.test','分页参与人','分页回信地址']);$poolMember=(int)$pdo->lastInsertId();
    $pdo->prepare('INSERT INTO postmark_pool_allocations(member_id,item_id,quantity) VALUES(?,?,?)')->execute([$poolMember,$itemId,$quantity]);
    for($j=1;$j<=$quantity;$j++){
        $unitToken=bin2hex(random_bytes(16));$unitCode='DISPATCH-PAGE-'.$group.'-'.$j.($group===0&&$j===1?'%_':'');
        $pdo->prepare("INSERT INTO postmark_units(letter_id,item_id,member_id,code,public_token,received_date,origin_status) VALUES(?,?,?,?,?,'2000-01-02','received')")->execute([$letterId,$itemId,$poolMember,$unitCode,$unitToken]);
        $dispatchUnits[$group][]=['id'=>(int)$pdo->lastInsertId(),'code'=>$unitCode,'token'=>$unitToken];
    }
}
$dispatchPath='dispatch.php?participant='.$dispatchPeople[0];
$dp1=fixture_data($dispatchPath,null,$token);$dp2=fixture_data($dispatchPath.'&page=2',null,$token);$dp3=fixture_data($dispatchPath.'&page=3',null,$token);
check($dp1['total']===62&&$dp1['pages']===3&&count($dp1['rows'])===25&&count($dp3['rows'])===12,'dispatch pages are bounded with full matching count');
check($dp1['counts']===['total'=>62,'letters'=>2,'batches'=>0,'missing'=>0,'ready'=>62,'sent'=>0],'dispatch aggregates cover all matching units');
check(array_column(array_merge($dp1['rows'],$dp2['rows'],$dp3['rows']),'id')===array_column(array_merge($dispatchUnits[0],$dispatchUnits[1]),'id'),'dispatch stable pages have no duplicates or missing units');
foreach(['%','_'] as $literal)check(fixture_data($dispatchPath.'&q='.urlencode($literal),null,$token)['total']===1,'dispatch search treats wildcard as literal');
check(fixture_data($dispatchPath.'&q='.urlencode("%' OR 1=1 --"),null,$token)['total']===0,'dispatch SQL input cannot change query');
check(fixture_data($dispatchPath.'&state=sent',null,$token)['rows']===[],'dispatch state filtering occurs before pagination');
$ready=fixture_data('dispatch.php?view=ready&participant='.$dispatchPeople[0],null,$token);
check(count($ready)===62,'quick packing reads all ready units across pages');
check(call_api('dispatch.php?view=ready&participant='.$dispatchPeople[1],null,$token)[0]===422,'over 100 ready units are rejected instead of silently truncated');
$off=end($dispatchUnits[1]);$lookup=fixture_data('dispatch.php?view=unit&token='.$off['token'],null,$token);
check($lookup['id']===$off['id']&&$lookup['letter_revision']===1,'off-page token lookup returns current revision');
check(fixture_data('dispatch.php?view=unit&code='.urlencode($off['code']),null,$token)['id']===$off['id'],'off-page printed code lookup');
check(call_api('dispatch.php?view=unit&token='.$off['token'],null,$memberToken)[0]===422,'dispatch lookup cannot cross accounts');
check(fixture_data($dispatchPath,null,$memberToken)['total']===0,'dispatch page counts remain tenant isolated');
check(call_api($dispatchPath)[0]===401,'dispatch page still requires authentication');
$users=fixture_data('dispatch.php?view=users&q=dispatch-page-',null,$token);$personRows=array_values(array_filter($users['rows'],fn($r)=>$r['participant_id']===$dispatchPeople[0]));
check(count($personRows)===1&&array_keys($personRows[0])===['participant_id','display_name','email'],'participant dropdown has one compact entry per identity');
$directory='dispatch.php?view=users&q='.urlencode('分页参与人').'&page_size=1';
$firstPerson=fixture_data($directory,null,$token);
$lastPerson=fixture_data($directory.'&page=99',null,$token);
check($firstPerson['total']===2&&$lastPerson['page']===2&&array_column(array_merge($firstPerson['rows'],$lastPerson['rows']),'participant_id')===$dispatchPeople,'directory deduplicates before paging and clamps to last page');
check(fixture_data('dispatch.php?view=users&q=P-'.$dispatchPeople[0],null,$token)['total']===1,'directory supports printed P-ID');
check(fixture_data('dispatch.php?view=users&q=%25',null,$token)['total']===0,'directory percent search is literal');
check(fixture_data($directory,null,$memberToken)['total']===0,'directory cannot enumerate another account participants');
check(call_api('dispatch.php?view=users&page_size=26',null,$token)[0]===422,'directory enforces its page limit');
foreach(['page=0','page[]=1','page=1000001','page_size=101','q[]=x','q='.str_repeat('x',201),'state=bad','participant=bad','view[]=list','view=unknown','view=batches&page_size=11','view=batches&token=bad','view=unit','view=unit&token='.str_repeat('a',32).'&code=x'] as $bad)check(call_api('dispatch.php?'.$bad,null,$token)[0]===422,'reject malformed dispatch query '.$bad);
// Select beyond the first page and span both source letters.
$chosen=array_merge(array_slice($ready,0,15),array_slice($ready,32,15));
$pack=['units'=>array_map(fn($r)=>['id'=>$r['id'],'revision'=>$r['letter_revision']],$chosen),'return_address'=>'跨页装包地址'];
$packed=fixture_data('dispatch.php',$pack,$token,'POST',201);
check(call_api('dispatch.php',$pack,$token,'POST')[0]===409,'stale/repeated cross-page packing cannot duplicate entries');
$batchPage=fixture_data('dispatch.php?view=batches&participant='.$dispatchPeople[0],null,$token);
check($batchPage['total']===1&&count($batchPage['rows'])===30,'batch detail includes all 30 units despite 25-unit list page');
$batchCode=$batchPage['rows'][0]['batch_token'];
check(count(fixture_data('dispatch.php?view=batches&token='.$batchCode.'&q=no-match&state=sent',null,$token)['rows'])===30,'batch lookup is independent of unit text/state filters');
check(fixture_data('dispatch.php?view=batches&token='.$batchCode,null,$memberToken)['total']===0,'batch token lookup is tenant isolated');
$after=fixture_data($dispatchPath.'&state=ready&page=3',null,$token);
check($after['total']===32&&$after['page']===2&&count($after['rows'])===7,'packing clamps reduced ready list to last available page');
check(fixture_data($dispatchPath.'&state=batched',null,$token)['counts']['batches']===1,'full filtered batch count is not based on displayed page');
// Several batches exercise independent batch pagination. Fixtures remain isolated.
for($n=0;$n<6;$n++){
    $pdo->prepare("INSERT INTO postmark_dispatch_batches(batch_no,participant_id,display_name,email,return_address,public_token) VALUES(?,?,'分页参与人','dispatch-page-1@example.test','分页地址',?)")->execute(['DISPATCH-BATCH-'.$n,$dispatchPeople[1],bin2hex(random_bytes(16))]);
    $pdo->prepare('INSERT INTO postmark_dispatch_entries(unit_id,batch_id) VALUES(?,?)')->execute([$dispatchUnits[2][$n]['id'],(int)$pdo->lastInsertId()]);
}
$bp=fixture_data('dispatch.php?view=batches&participant='.$dispatchPeople[1],null,$token);$bp2=fixture_data('dispatch.php?view=batches&participant='.$dispatchPeople[1].'&page=2',null,$token);
check($bp['total']===6&&$bp['pages']===2&&count($bp['rows'])===5&&count($bp2['rows'])===1,'batch pages are bounded independently of unit pages');
check(count(array_unique(array_column(array_merge($bp['rows'],$bp2['rows']),'batch_id')))===6,'batch pagination has no duplicates');
