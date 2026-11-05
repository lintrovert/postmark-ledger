<?php
// Disposable accounts and images from postmark-smoke.php.
$atlasInput=['stamp_name'=>'湖畔风景','stamp_no'=>'01','scope'=>'domestic','province'=>'360000','city'=>'360100','district'=>'360111',
    'office_kind'=>'邮政支局','office_name'=>'样例支局','stamp_kind'=>'风景日戳','device'=>'回墨、钢戳','upper_ring'=>'测试上环','lower_ring'=>'测试下环','share'=>'1'];
$new=fixture_data('stamp-atlas.php',$atlasInput,$aliceToken,'POST');
$stampId=$new['id'];
$atlasRows=static fn($view,$auth,$suffix='')=>fixture_data('stamp-atlas.php?view='.$view.$suffix,null,$auth)['rows'];
$stub=$atlasRows('mine',$aliceToken)[0];
check($stub['visibility']==='pending' && array_diff(array_keys($stub),['id','revision','visibility','updated_at'])===[],'Owner sees only review status');
check(fixture_data('stamp-atlas.php?offices=1&view=mine',null,$aliceToken)['offices']===[],'Pending submissions never identify an office even to the owner');
check(!$atlasRows('mine',$aliceToken,'&query='.urlencode('湖畔')),'Search cannot reveal a pending entry');
check(call_api('stamp-atlas.php?public=1',null,'')[0]===403,'Guest map closed by default');
check((int)$pdo->query("SELECT COUNT(*) FROM postmark_atlas_reviews WHERE review_source='system' AND decision='validated'")->fetchColumn()===1,'System verification logged independently');
check(!$atlasRows('shared',$token),'Unapproved stamps stay private');
check(call_api('stamp-atlas.php?view=review',null,$aliceToken)[0]!==200,'Member cannot open review');
check(count($atlasRows('review',$token))===1,'Moderator sees submission');
fixture_data('stamp-atlas.php',['action'=>'approve','id'=>$stampId,'revision'=>1],$token,'POST');
check($atlasRows('mine',$aliceToken)[0]['stamp_no']==='01','Owner sees approved print number');
fixture_data('stamp-atlas.php',['action'=>'policy','guest_open'=>true],$token,'POST');
check(count(fixture_data('stamp-atlas.php?public=1',null,'')['rows'])===1,'Guest sees approved only after administrator enables access');
check(call_api('stamp-atlas.php?public=1&view=review',null,'')[0]===403,'Guest cannot read submissions');
check(count($atlasRows('shared',$token,'&district=360111&city=360100&province=360000&device='.urlencode('回墨')))===1,'Shared filter by county and device');
check(count($atlasRows('shared',$token,'&stamp_kind='.urlencode('景戳').'&device='.urlencode('钢戳')))===1,'Scenic alias and multiple device tags');
check(!$atlasRows('shared',$token,'&device='.urlencode('光敏')),'Different device excluded');
check(call_api('stamp-atlas.php',['action'=>'delete','id'=>$stampId,'revision'=>1],$token,'POST')[0]===409,'Other owners cannot delete private original');
$img=imagecreatetruecolor(32,32);$file=$root.'/atlas.jpg';imagejpeg($img,$file);imagedestroy($img);
[$http]=call_api('stamp-atlas.php',['id'=>$stampId,'revision'=>'1','scope'=>'international','country'=>'日本','stamp_name'=>'京都風景印','photo'=>new CURLFile($file,'image/jpeg','stamp.jpg')],$aliceToken,'POST',true);
check($http===200,'International minimal input and image');
check(!$atlasRows('shared',$token),'Withdrawing removes shared photo and listing');
check(call_api('stamp-atlas.php?view=mine&id='.$stampId.'&image=thumb',null,$aliceToken)[0]===404,'Pending thumbnail hidden even from uploader');
check(!fixture_data('stamp-atlas.php?public=1',null,'')['rows'],'Editing unpublishes the old copy');
check(call_api('stamp-atlas.php?view=review&id='.$stampId.'&image=thumb',null,$token)[0]===200,'Reviewer can inspect pending image');
check(call_api('stamp-atlas.php?view=shared&id='.$stampId.'&image=full',null,$token)[0]===404,'Withdrawn image inaccessible');
$overseas=fixture_data('letters.php',['record_kind'=>'postmark','institution_name'=>'京都郵便局','destination_scope'=>'international','destination_country'=>'日本','requested_postmark'=>'風景印'],$token,'POST',201);
check($overseas['destination_scope']==='international' && $overseas['destination_country']==='日本' && $overseas['recipient_name']==='' && $overseas['postal_code']==='','Global letter needs no domestic address fields');
fixture_data('letters.php?id='.$overseas['id'],['revision'=>$overseas['revision']],$token,'DELETE');
fixture_data('stamp-atlas.php',['action'=>'approve','id'=>$stampId,'revision'=>2],$token,'POST');
check(call_api('stamp-atlas.php?public=1&id='.$stampId.'&image=full',null,'')[0]===200,'Approved image on open guest map');
fixture_data('stamp-atlas.php',['action'=>'policy','guest_open'=>false],$token,'POST');
check(call_api('stamp-atlas.php?public=1&id='.$stampId.'&image=full',null,'')[0]===403,'Disabling guest map also closes images');
check(call_api('stamp-atlas.php?view=shared&id='.$stampId.'&revision=1&image=full',null,$token)[0]===404,'Old image URL cannot return a newer revision');
fixture_data('stamp-atlas.php',['action'=>'revoke','id'=>$stampId,'revision'=>2,'reason_code'=>'inscription'],$token,'POST');
$ownerStub=$atlasRows('mine',$aliceToken)[0];
check($ownerStub['reason_code']==='inscription' && !isset($ownerStub['upper_ring'],$ownerStub['photo'],$ownerStub['stamp_name']),'Returned submission shows reason without original data');
check(call_api('stamp-atlas.php?history=1&id='.$stampId,null,$aliceToken)[0]===403,'Review log restricted to moderators');
$history=fixture_data('stamp-atlas.php?history=1&id='.$stampId,null,$token)['events'];
check($history[0]['decision']==='revoke' && $history[0]['reason_code']==='inscription','Moderator sees decision and matching feedback');
$replacement=['action'=>'resubmit','id'=>$stampId,'revision'=>2,'scope'=>'international','stamp_name'=>'修订稿'];
fixture_data('stamp-atlas.php',$replacement,$aliceToken,'POST');
check(call_api('stamp-atlas.php',$replacement,$aliceToken,'POST')[0]===409,'Cannot replay resubmission');
$pending=$atlasRows('review',$token)[0];check((int)$pending['revision']===3 && !(int)$pending['has_photo'] && $pending['address']==='' && $pending['country']==='','Blank resubmission drops hidden old fields and photograph');
check(!isset($atlasRows('mine',$aliceToken)[0]['reason_code']),'Pending status never exposes previous feedback');
check(call_api('stamp-atlas.php',['action'=>'reject','id'=>$stampId,'revision'=>3,'reason_code'=>'free-text'],$token,'POST')[0]===422,'Only defined feedback codes permitted');
fixture_data('stamp-atlas.php',['action'=>'reject','id'=>$stampId,'revision'=>3,'reason_code'=>'imprint'],$token,'POST');
check($atlasRows('mine',$aliceToken)[0]['reason_code']==='imprint','Feedback follows current revision');
fixture_data('stamp-atlas.php',['action'=>'delete','revision'=>3,'id'=>$stampId],$aliceToken,'POST');


$submit=['scope'=>'domestic','stamp_name'=>'日戳','office_name'=>'同名局','address'=>'甲街','stamp_kind'=>'普通日戳','longitude'=>'115.88','latitude'=>'28.68'];
$placeId=fixture_data('stamp-atlas.php',$submit,$aliceToken,'POST')['id'];
fixture_data('stamp-atlas.php',['action'=>'approve','id'=>$placeId,'revision'=>1],$token,'POST');
$group=fixture_data('stamp-atlas.php?offices=1',null,$token)['offices'][0]['office_key'];
// Populate more than one page of stamps AND offices in the disposable shared catalog.
$q=$pdo->prepare("INSERT INTO postmark_atlas_shared(id,owner_id,visibility,scope,country,province,city,district,office_kind,office_name,address,postal_code,stamp_name,stamp_no,stamp_kind,device,upper_ring,lower_ring,longitude,latitude,updated_at)
VALUES(?,'root',?,'domestic','中国大陆','','','','','同名局',?,'',?,'01',?,'','','',?,?,UTC_TIMESTAMP())");
for($i=0;$i<15;$i++){
    $q->execute([bin2hex(random_bytes(16)),'approved','乙街'.$i,'风景'.$i,'风景日戳',115.88,28.68]);
    $q->execute([bin2hex(random_bytes(16)),'approved','甲街','风景'.$i,'风景日戳',null,null]);
}
$q->execute([bin2hex(random_bytes(16)),'pending','隐藏街道','待审','风景日戳',1,1]);
$q->execute([bin2hex(random_bytes(16)),'approved','未定位','','风景日戳',null,null]);
$filter='&stamp_kind='.urlencode('风景日戳');
$offices=fixture_data('stamp-atlas.php?offices=1&page=2'.$filter,null,$token)['offices'];
check(count($offices)===17,'All filtered offices including unmapped and co-located branches, independent of list pagination');
$byKey=array_column($offices,null,'office_key');
check($byKey[$group]['matched']===15 && $byKey[$group]['total']===16 && $byKey[$group]['position']!==null,'Office totals and map position include another approved geolocated stamp');
check(!in_array('隐藏街道',array_column($offices,'address'),true),'Unapproved offices hidden from shared map');
check(count(fixture_data('stamp-atlas.php?view=mine&offices=1',null,$aliceToken)['offices'])===1,'Personal map excludes other owners');
$detail='stamp-atlas.php?office='.$group;
$first=fixture_data($detail,null,$aliceToken);
$next=fixture_data($detail.'&page=2',null,$aliceToken);
check(count($first['rows'])===12 && $first['more'] && count($next['rows'])===4,'All stamps in an office can be loaded, including later pages');
check(count(fixture_data($detail.$filter.'&page=2',null,$aliceToken)['rows'])===3,'Filtered office details retain matching criteria');
check(call_api('stamp-atlas.php?public=1&offices=1',null,'')[0]===403,'Closing guest map also closes office overview');
check(call_api($detail.'&public=1',null,'')[0]===403,'Closing guest map also closes office stamp list');

$moderationOffices=fixture_data('stamp-atlas.php?view=review&offices=1',null,$token)['offices'];
$hidden=array_values(array_filter($moderationOffices,static fn($r)=>$r['address']==='隐藏街道'))[0];
check(fixture_data('stamp-atlas.php?office='.$hidden['office_key'],null,$aliceToken)['rows']===[],'A pending-only office key does not unlock stamps on the shared layer');
check(call_api('stamp-atlas.php?view=review&office='.$hidden['office_key'],null,$aliceToken)[0]===403,'Member cannot open moderator office detail');
fixture_data('stamp-atlas.php',['action'=>'policy','guest_open'=>true],$token,'POST');
$guestOffices=fixture_data('stamp-atlas.php?public=1&offices=1'.$filter,null,'')['offices'];
check(array_column($guestOffices,'office_key')===array_column($offices,'office_key'),'Guest overview matches the approved collection only');
check(count(fixture_data('stamp-atlas.php?public=1&office='.$group.'&page=2',null,'')['rows'])===4,'Authorized guest can page through all visible office stamps');
fixture_data('stamp-atlas.php',['action'=>'policy','guest_open'=>false],$token,'POST');
check(call_api('stamp-atlas.php?public=1&basemap=1&lng=115&lat=28&width=300&height=200&zoom=9',null,'')[0]===403,'Closing visitor access gates the interactive base map');
