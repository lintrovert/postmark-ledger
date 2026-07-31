<?php
// Uses only the smoke runner's disposable local database.
$pdo->exec('USE `'.$name.'`');$printIds=[];$printTokens=[];
$insert=$pdo->prepare("INSERT INTO postmark_letters(letter_no,record_kind,institution_name,address,public_token,sent_date,returned_date,delivered_date,created_at,notes,return_address,visitor_message) VALUES(?,?,?,?,?,?,?,?,'2001-01-01 00:00:00',?,'','')");
for($i=1;$i<=105;$i++){
    $printTokens[$i]=bin2hex(random_bytes(16));
    $insert->execute(['PRINTCASE-'.$i,$i>=76&&$i<=100?'postcard':'postmark',$i===1?'百分比%和下划线_':'打印收件人 '.$i,'打印测试地址',$printTokens[$i],$i<=25?null:'2001-03-01',$i>=51&&$i<=75?'2001-03-02':null,$i>=76&&$i<=100?'2001-03-02':null,$i===1?" \t=HYPERLINK(\"test\")\r\n第二行":'']);
    $printIds[$i]=(int)$pdo->lastInsertId();
}
$pp='letters.php?view=print&q=PRINTCASE';$pages=[];
for($i=1;$i<=5;$i++)$pages[]=fixture_data($pp.'&page='.$i,null,$token);
check($pages[0]['total']===105&&$pages[0]['pages']===5&&count($pages[0]['cards'])===25&&count($pages[4]['cards'])===5,'print list pagination bounds and totals');
check(array_column(array_merge(...array_column($pages,'cards')),'id')===array_reverse(array_values($printIds)),'print pages have stable order at equal creation times');
check($pages[0]['counts']===['all'=>105,'pending'=>25,'sent'=>30,'returned'=>25,'delivered'=>25],'print status counters cover complete matching set');
$sent=fixture_data($pp.'&status=sent',null,$token);check($sent['total']===30&&$sent['counts']['all']===105,'print status tab keeps other counts under same text/date filters');
check(fixture_data($pp.'&kind=postcard',null,$token)['total']===25,'print kind filter is server side');
check(fixture_data($pp.'&incoming=1',null,$token)['total']===25,'print returned filter');
check(fixture_data($pp.'&incoming=0',null,$token)['total']===80,'print not returned includes pending and postcards');
check(fixture_data($pp.'&from=2001-03-01&to=2001-03-01',null,$token)['total']===80,'inclusive print date range excludes undated drafts');
check(fixture_data($pp.'&from=2001-03-02',null,$token)['total']===0,'print date filter empty set');
$sort=fixture_data($pp.'&sort=sent_asc',null,$token);check($sort['cards'][0]['id']===$printIds[26],'ascending send date puts undated records last and breaks ties by ID');
$sort=fixture_data($pp.'&sort=sent_desc',null,$token);check($sort['cards'][0]['id']===$printIds[105],'descending send date stable ordering');
check(fixture_data('letters.php?view=print&q=%25',null,$token)['total']>=1,'print percent literal search accepted');
check(fixture_data('letters.php?view=print&q='.urlencode("%' OR 1=1 --"),null,$token)['total']===0,'print search cannot change SQL');
$picked=[$printIds[1],$printIds[105],$printIds[26]];
$preview=fixture_data('letters.php?view=print&ids='.implode(',',$picked),null,$token);
check(array_column($preview['cards'],'id')===$picked&&$preview['total']===3,'off-page print lookup returns every selected record in selection order');
check($preview['cards'][0]['record_no']==='PRINTCASE-1'&&$preview['cards'][0]['public_token']===$printTokens[1],'print metadata preserves QR token and label number');
check(call_api('letters.php?view=print&ids='.$printIds[1].',999999999',null,$token)[0]===409,'missing selected record rejects whole print request');
check(fixture_data($pp,null,$memberToken)['total']===0,'print pages remain account isolated');
check(call_api('letters.php?view=print&ids='.$printIds[1],null,$memberToken)[0]===409,'off-page print cannot read another account');
foreach(['page=0','page[]=1','page_size=101','page=1000001','status=bad','from=2001-02-30','from=2001-03-02&to=2001-03-01','incoming=2','sort=bad','q[]=x','q='.str_repeat('x',201),'ids=','ids=1,1','ids=-1','ids=1%20OR%201','ids='.implode(',',range(1,101))] as $bad)check(call_api('letters.php?view=print&'.$bad,null,$token)[0]===422,'invalid print query rejected '.$bad);
$mailBefore=count(file($root.'/mail-submissions'));
[$status,,$csv]=call_api('letters.php?view=export&q=PRINTCASE',null,$token);
check($status===200&&str_starts_with($csv,"\xEF\xBB\xBF"),'CSV download is UTF-8 with BOM');
$csvFile=fopen('php://temp','w+');fwrite($csvFile,substr($csv,3));rewind($csvFile);$csvRows=[];while(($row=fgetcsv($csvFile,0,',','"',''))!==false)$csvRows[]=$row;fclose($csvFile);
check(count($csvRows)===106&&count($csvRows[0])===17,'export includes all 105 matches beyond current page with stable 17 columns');
$danger=array_values(array_filter($csvRows,fn($r)=>$r[0]==='PRINTCASE-1'))[0];
check($danger[15]==="' \t=HYPERLINK(\"test\")\r\n第二行",'CSV formulas neutralized and quoted newlines preserved');
check(!str_contains($csv,$printTokens[1]),'CSV does not contain QR credentials');
[$status,,$csv]=call_api('letters.php?view=export&ids='.implode(',',$picked),null,$token);check($status===200&&substr_count($csv,'"PRINTCASE-')===3,'selected export includes off-page IDs only');
[$status,,$csv]=call_api('letters.php?view=export&q=PRINTCASE&status=sent&from=2001-03-01&to=2001-03-01',null,$token);check($status===200&&substr_count($csv,'"PRINTCASE-')===30,'export uses identical status and date filters');
check(call_api('letters.php?view=export&q=PRINTCASE',null,$memberToken)[0]===422,'export cannot read another account');
check(call_api('letters.php?view=export&q=PRINTCASE')[0]===401,'CSV download requires authentication');
check(call_api('letters.php?view=export&ids='.$printIds[1].',999999999',null,$token)[0]===409,'missing selected export record rejects partial download');
check(count(file($root.'/mail-submissions'))===$mailBefore,'print queries and export do not submit mail');
$pdo->prepare('DELETE FROM postmark_letters WHERE id IN ('.implode(',',array_fill(0,5,'?')).')')->execute(array_slice(array_values($printIds),0,5));
$clamp=fixture_data($pp.'&page=5',null,$token);check($clamp['page']===4&&$clamp['total']===100&&count($clamp['cards'])===25,'print list clamps after final page is deleted');
