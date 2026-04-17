<?php
// Included after the workflow fixtures; only the disposable test database is used.
$pdo->exec('USE `'.$name.'`');$listIds=[];$listTokens=[];
$insert=$pdo->prepare("INSERT INTO postmark_letters(letter_no,record_kind,institution_name,address,requested_postmark,postcard_subject,sent_date,returned_date,return_address,notes,visitor_message,public_token,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?, '2000-01-01 00:00:00')");
for($i=1;$i<=62;$i++){
    $listTokens[$i]=bin2hex(random_bytes(16));
    $insert->execute(['PAGECASE-PM-'.$i,'postmark',$i===61?'百分比%和下划线_':($i===62?'百分比普通和下划线普通':'分页邮局 '.$i),'测试地址','分页纪念戳','',$i>20?'2000-01-01':null,$i>40?'2000-01-02':null,'','','',$listTokens[$i]]);$listIds[$i]=(int)$pdo->lastInsertId();
}
for($i=1;$i<=3;$i++)$insert->execute(['PAGECASE-PC-'.$i,'postcard','分页收件人','测试地址','','分页主题',null,null,'','','',bin2hex(random_bytes(16))]);
$listPath='letters.php?view=list&kind=postmark&q=PAGECASE&page_size=25';
$first=fixture_data($listPath,null,$token);$second=fixture_data($listPath.'&page=2',null,$token);$third=fixture_data($listPath.'&page=3',null,$token);
check($first['total']===62&&$first['pages']===3&&count($first['rows'])===25&&count($third['rows'])===12,'server pagination total and bounded rows');
check(array_column(array_merge($first['rows'],$second['rows'],$third['rows']),'id')===array_reverse(array_values($listIds)),'stable descending order without duplicates at equal timestamps');
check(fixture_data($listPath.'&status=pending',null,$token)['total']===20,'pending filtered on server');
check(fixture_data($listPath.'&status=sent',null,$token)['total']===20,'sent excludes returned');
check(fixture_data($listPath.'&status=returned',null,$token)['total']===22,'returned filter and count agree');
check(fixture_data('letters.php?view=list&kind=postcard&q=PAGECASE',null,$token)['total']===3,'kind separated before pagination');
check(fixture_data('letters.php?view=list&kind=postmark&q='.urlencode('%'),null,$token)['total']===1,'percent search is literal');
check(fixture_data('letters.php?view=list&kind=postmark&q='.urlencode('_'),null,$token)['total']===1,'underscore search is literal');
$empty=fixture_data('letters.php?view=list&q='.urlencode("%' OR 1=1 --"),null,$token);check($empty['total']===0&&$empty['rows']===[]&&$empty['page']===1&&$empty['pages']===1,'search parameters cannot alter SQL and empty page is valid');
$pdo->prepare('UPDATE postmark_letters SET return_tracking_number=? WHERE id=?')->execute(['RETURN-PAGECASE-FIND',$listIds[5]]);
check(fixture_data('letters.php?view=list&q=RETURN-PAGECASE-FIND',null,$token)['rows'][0]['id']===$listIds[5],'return tracking searchable');
foreach(['page=0','page=-1','page=1.5','page[]=1','page=1000001','page_size=101','page_size=0','status=unknown','status[]=pending','q[]=x','q='.str_repeat('x',201),'kind[]=postmark','view[]=list'] as $invalid)check(call_api('letters.php?view=list&'.$invalid,null,$token)[0]===422,'reject malformed list filter '.$invalid);
check(fixture_data($listPath,null,$memberToken)['total']===0,'pagination does not cross account boundary');
$deep=fixture_data('letters.php?id='.$listIds[1],null,$token);$byToken=fixture_data('letters.php?token='.$listTokens[1],null,$token);
check($deep['id']===$byToken['id']&&$byToken['returned_date']===null&&$byToken['revision']===1,'off-page ID and package token lookup are read-only');
check(call_api('letters.php?token='.$listTokens[1],null,$memberToken)[0]===422,'token lookup cannot cross accounts');
check(call_api('letters.php?token='.$listTokens[1])[0]===401,'package lookup still requires login');
foreach([1=>'enclosed',2=>'direct',3=>'enclosed'] as $i=>$mode){
    $id=$listIds[$i];$pdo->prepare('INSERT INTO postmark_pool_plans(letter_id,inventory_closed) VALUES(?,1)')->execute([$id]);
    $pdo->prepare("INSERT INTO postmark_pool_items(letter_id,name,quantity,mailing_mode) VALUES(?,'明信片',1,?)")->execute([$id,$mode]);$item=(int)$pdo->lastInsertId();
    $pdo->prepare('INSERT INTO postmark_units(letter_id,item_id,code,public_token,origin_status) VALUES(?,?,?,?,?)')->execute([$id,$item,'PAGECASE-UNIT-'.$i,bin2hex(random_bytes(16)),$i===3?'lost':'pending']);
}
$missing=fixture_data($listPath.'&status=missing',null,$token);
check($missing['total']===2&&array_column($missing['rows'],'id')===[$listIds[3],$listIds[1]],'missing filter excludes direct pieces and includes lost');
check(array_column($missing['rows'],'missing_count')===[1,1],'missing counts match filter');
$pdo->prepare('DELETE FROM postmark_letters WHERE id IN ('.implode(',',array_fill(0,12,'?')).')')->execute(array_slice(array_values($listIds),0,12));
$clamped=fixture_data($listPath.'&page=3',null,$token);check($clamped['page']===2&&$clamped['total']===50&&count($clamped['rows'])===25,'deleting last-page records clamps to last available page');
$printed=fixture_data('letters.php?view=print&kind=postmark',null,$token);check(count($printed['cards'])===25&&$printed['total']>25&&!array_filter($printed['cards'],fn($r)=>$r['record_kind']!=='postmark'),'print metadata is paged and applies kind filter');
