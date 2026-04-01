<?php
$statusCard=notice_http('cards.php',['call_sign'=>'N0STATUS','sent_date'=>'2026-01-01','address'=>'Fixture','notification'=>['email'=>'status@example.test']],'POST');
verify_notice($statusCard[0]===201,'Status fixture card');$statusId=(int)$statusCard[1]['data']['id'];$mailCount=count(notice_messages());
verify_notice(notice_http('notifications.php?action=status&card_ids='.$statusId,null,'GET',false)[0]===401,'Status requires authentication');
foreach(['','0','1,0','1,x','9223372036854775808',implode(',',array_fill(0,101,'1'))] as $bad)verify_notice(notice_http('notifications.php?action=status&card_ids='.rawurlencode($bad))[0]===422,'Invalid status IDs rejected');
foreach([['draft',false,false,true],['pending',false,false,true],['sending',false,false,false],['sending',true,true,false],['sent',false,false,false],['failed',false,true,false],['unknown',false,true,false]] as [$status,$stale,$retry,$send]){
    $pdo->prepare("UPDATE qsl_card_notifications SET status=?,attempts=2,last_error='Mock diagnostic',attempted_at=DATE_SUB(UTC_TIMESTAMP(),INTERVAL ".($stale?'6':'0')." MINUTE) WHERE card_id=?")->execute([$status,$statusId]);
    $before=$pdo->query('SELECT * FROM qsl_card_notifications WHERE card_id='.$statusId)->fetch();
    $response=notice_http('notifications.php?action=status&card_ids='.$statusId.','.$statusId.',999999');verify_notice($response[0]===200&&count($response[1]['data']['rows'])===1,'Status deduplication and missing rows');
    $item=$response[1]['data']['rows'][0];verify_notice($item['status']===$status&&$item['can_retry']===$retry&&$item['can_send']===$send&&$item['stale']===$stale,'Status capability '.$status);
    verify_notice($item['confirm_required']===($status==='unknown'||$stale),'Uncertain status confirmation');
    verify_notice(!str_contains($response[2],'status@example.test')&&!str_contains($response[2],$statusCard[1]['data']['public_token'])&&!array_intersect(['body','subject','request_key'],array_keys($item)),'Read-only status excludes private content');
    verify_notice($before===$pdo->query('SELECT * FROM qsl_card_notifications WHERE card_id='.$statusId)->fetch(),'GET status cannot mutate mail');
    if(in_array($status,['pending','sent'],true)||$status==='sending'&&!$stale)verify_notice(notice_http('notifications.php',['card_id'=>$statusId,'action'=>'retry','confirm_unknown'=>true],'POST')[0]===409,'Non-retryable status server guard');
    if($status==='unknown'||$stale)verify_notice(notice_http('notifications.php',['card_id'=>$statusId,'action'=>'retry'],'POST')[0]===409,'Uncertain retry needs explicit consent');
}
verify_notice(count(notice_messages())===$mailCount,'Status reads and blocked retries send no mail');
$pdo->exec('UPDATE qsl_notification_settings SET enabled=0 WHERE id=1');
$disabled=notice_http('notifications.php?action=status&card_ids='.$statusId)[1]['data'];verify_notice(!$disabled['enabled']&&!$disabled['rows'][0]['can_retry'],'Disabled service still permits status reads, not retries');
$pdo->exec('UPDATE qsl_notification_settings SET enabled=1 WHERE id=1');
echo "PASS: read-only bounded mail status, all state capabilities, stale-send guard, explicit retry consent, no private bodies or recipient/token data.\n";
