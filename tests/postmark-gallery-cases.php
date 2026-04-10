<?php
// Disposable integration fixtures; no external image or email requests.
$pdo->exec('USE `'.$name.'`');$galleryIds=[];$galleryImages=[];
$galleryInsert=$pdo->prepare("INSERT INTO postmark_letters(letter_no,record_kind,institution_name,address,requested_postmark,postcard_subject,sent_date,returned_date,delivered_date,return_address,notes,visitor_message,public_token,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?, '2000-01-03 10:00:00')");
$imageInsert=$pdo->prepare('INSERT INTO postmark_images(letter_id,image_data,thumbnail,width,height) VALUES(?,?,?,?,?)');$fixtureImage=file_get_contents($root.'/image.png');
for($i=1;$i<=31;$i++){
    $kind=$i<=10?'postmark':'postcard';
    $galleryInsert->execute(['GALLERYCASE-'.$i,$kind,$i===1?'图库%_样本':'图库样本 '.$i,'私密测试地址',$kind==='postmark'?'图库邮戳':'',$kind==='postcard'?'图库主题':'','2000-01-01',$i<=10?'2000-01-05':null,$i>10&&$i<=20?'2000-01-04':null,'','','',bin2hex(random_bytes(16))]);
    $galleryIds[$i]=(int)$pdo->lastInsertId();if($i===31)continue;
    $imageInsert->execute([$galleryIds[$i],$fixtureImage,$fixtureImage,80,60]);$galleryImages[$i]=(int)$pdo->lastInsertId();
}
$imageInsert->execute([$galleryIds[1],$fixtureImage,$fixtureImage,80,60]);
$galleryPath='letter-images.php?gallery=1&q=GALLERYCASE';$gallery=fixture_data($galleryPath,null,$token);
check($gallery['total']===30&&$gallery['pages']===2&&count($gallery['rows'])===24,'gallery default is bounded to 24 records with images');
$galleryLast=fixture_data($galleryPath.'&page=2',null,$token);check(count($galleryLast['rows'])===6,'gallery second page bounded');
$expected=array_merge(array_reverse(array_slice($galleryIds,0,10)),array_reverse(array_slice($galleryIds,10,10)),array_reverse(array_slice($galleryIds,20,10)));
check(array_column(array_merge($gallery['rows'],$galleryLast['rows']),'id')===$expected,'gallery sorts by returned then delivered then creation day, stable ID ties');
$firstLetter=array_values(array_filter($gallery['rows'],fn($r)=>$r['id']===$galleryIds[1]))[0];
check($firstLetter['image_count']===2&&$firstLetter['image_id']===$galleryImages[1],'multiple images count once and use deterministic first thumbnail');
check(!array_diff(array_keys($firstLetter),['id','letter_no','record_kind','institution_name','requested_postmark','postcard_subject','returned_date','delivered_date','created_at','image_id','image_count']),'gallery metadata contains no image bytes, address or token');
check(fixture_data($galleryPath.'&kind=postmark',null,$token)['total']===10,'gallery kind filter postmark');
check(fixture_data($galleryPath.'&kind=postcard',null,$token)['total']===20,'gallery kind filter postcard');
foreach(['%','_','图库%_样本'] as $q)check(fixture_data('letter-images.php?gallery=1&q='.urlencode($q),null,$token)['total']===1,'gallery literal search '.$q);
$empty=fixture_data('letter-images.php?gallery=1&q='.urlencode("' OR 1=1 --"),null,$token);check($empty['total']===0&&$empty['rows']===[]&&$empty['page']===1,'gallery search is parameterized');
check(fixture_data($galleryPath,null,$memberToken)['total']===0,'gallery account isolation');
check(call_api($galleryPath)[0]===401,'gallery anonymous denied');
foreach(['page=0','page[]=1','page=1000001','page_size=97','page_size=-1','kind=radio','kind[]=postmark','q[]=x','q='.str_repeat('x',201),'gallery[]=1','gallery=2'] as $bad)check(call_api('letter-images.php?gallery=1&'.$bad,null,$token)[0]===422,'gallery rejects invalid filter '.$bad);
$small=fixture_data($galleryPath.'&page_size=7&page=999',null,$token);check($small['page']===5&&count($small['rows'])===2,'gallery out-of-range page clamps');
$pdo->prepare('DELETE FROM postmark_images WHERE letter_id IN (?,?)')->execute([$galleryIds[21],$galleryIds[22]]);
$shrunk=fixture_data($galleryPath.'&page_size=7&page=5',null,$token);check($shrunk['page']===4&&$shrunk['total']===28&&count($shrunk['rows'])===7,'removing final gallery images clamps to remaining page');
