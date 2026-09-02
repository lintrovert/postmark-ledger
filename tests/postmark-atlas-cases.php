<?php
// Disposable accounts and images from postmark-smoke.php.
$atlasInput=['stamp_name'=>'湖畔风景','stamp_no'=>'01','scope'=>'domestic','province'=>'360000','city'=>'360100','district'=>'360111',
    'office_kind'=>'邮政支局','office_name'=>'样例支局','stamp_kind'=>'风景日戳','device'=>'回墨、钢戳','upper_ring'=>'测试上环','lower_ring'=>'测试下环','share'=>'1'];
$new=fixture_data('stamp-atlas.php',$atlasInput,$aliceToken,'POST');
$stampId=$new['id'];
$atlasRows=static fn($view,$auth,$suffix='')=>fixture_data('stamp-atlas.php?view='.$view.$suffix,null,$auth)['rows'];
check($atlasRows('mine',$aliceToken)[0]['stamp_no']==='01','Atlas preserves printed ID');
check((int)$pdo->query("SELECT COUNT(*) FROM postmark_atlas_reviews WHERE review_source='system' AND decision='validated'")->fetchColumn()===1,'System verification logged independently');
check(!$atlasRows('shared',$token),'Unapproved stamps stay private');
check(call_api('stamp-atlas.php?view=review',null,$aliceToken)[0]!==200,'Member cannot open review');
check(count($atlasRows('review',$token))===1,'Moderator sees submission');
fixture_data('stamp-atlas.php',['action'=>'approve','id'=>$stampId,'revision'=>1],$token,'POST');
check(count($atlasRows('shared',$token,'&district=360111&city=360100&province=360000&device='.urlencode('回墨')))===1,'Shared filter by county and device');
check(count($atlasRows('shared',$token,'&stamp_kind='.urlencode('景戳').'&device='.urlencode('钢戳')))===1,'Scenic alias and multiple device tags');
check(!$atlasRows('shared',$token,'&device='.urlencode('光敏')),'Different device excluded');
check(call_api('stamp-atlas.php',['action'=>'delete','id'=>$stampId,'revision'=>1],$token,'POST')[0]===409,'Other owners cannot delete private original');
$img=imagecreatetruecolor(32,32);$file=$root.'/atlas.jpg';imagejpeg($img,$file);imagedestroy($img);
[$http]=call_api('stamp-atlas.php',['id'=>$stampId,'revision'=>'1','scope'=>'international','country'=>'日本','stamp_name'=>'京都風景印','photo'=>new CURLFile($file,'image/jpeg','stamp.jpg')],$aliceToken,'POST',true);
check($http===200,'International minimal input and image');
check(!$atlasRows('shared',$token),'Withdrawing removes shared photo and listing');
check(call_api('stamp-atlas.php?view=mine&id='.$stampId.'&image=thumb',null,$aliceToken)[0]===200,'Owner can retrieve normalized thumbnail');
check(call_api('stamp-atlas.php?view=shared&id='.$stampId.'&image=full',null,$token)[0]===404,'Withdrawn image inaccessible');
$overseas=fixture_data('letters.php',['record_kind'=>'postmark','institution_name'=>'京都郵便局','destination_scope'=>'international','destination_country'=>'日本','requested_postmark'=>'風景印'],$token,'POST',201);
check($overseas['destination_scope']==='international' && $overseas['destination_country']==='日本' && $overseas['recipient_name']==='' && $overseas['postal_code']==='','Global letter needs no domestic address fields');
fixture_data('letters.php?id='.$overseas['id'],['revision'=>$overseas['revision']],$token,'DELETE');
fixture_data('stamp-atlas.php',['action'=>'delete','revision'=>2,'id'=>$stampId],$aliceToken,'POST');
