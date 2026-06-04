<?php
// Runs against the disposable installation with a fixture-only transport.
$japaneseCard=fixture_data('letters',['record_kind'=>'postcard','institution_name'=>'Fixture','notification_email'=>'language@example.test','mail_language'=>'ja'],$token,'POST',201);
fixture_data('letter-mail',['action'=>'print','letter_ids'=>[$japaneseCard['id']]],$token,'POST');
$languageRow=$pdo->query('SELECT language,subject FROM postmark_notifications WHERE letter_id='.(int)$japaneseCard['id'])->fetch(PDO::FETCH_ASSOC);
check($languageRow['language']==='ja' && str_contains($languageRow['subject'],'絵はがき'),'postcard queue freezes recipient language');
$policy=fixture_data('tracking-settings',null,$token);
check($policy['provider']==='' && !$policy['auto_enabled'] && !$policy['participant_refresh'],'tracking opt-in defaults');
check(call_api('tracking-settings',null,$aliceToken)[0]===403,'participants cannot configure provider credentials');
$policy['provider']='17track';
$policy['plain_prefixes']='7000，7120 888';
$secret='fixture-only-tracking-key';
$stored=fixture_data('tracking-settings',$policy+['key'=>$secret],$token,'PUT');
check($stored['plain_prefixes']==='7000,7120,888' && !isset($stored['credentials']) && !str_contains($pdo->query('SELECT credentials FROM postmark_tracking_settings')->fetchColumn(),$secret),'tracking credentials encrypted and omitted from responses');
$input=['institution_name'=>'物流测试','address'=>'测试地址','sent_date'=>date('Y-m-d')];
$row=fixture_data('letters',$input,$token,'POST',201);
$route='letter-tracking?owner=root&id='.$row['id'];
$setNumber=function($number,$carrier='china-post')use(&$row,$input,$token){
    $row=fixture_data('letters?id='.$row['id'],$input+['revision'=>$row['revision'],'tracking_number'=>$number,'outbound_carrier'=>$carrier],$token,'PUT');
};
foreach (['','7000123456789','7120123456789','8880123456789'] as $number) {
    $setNumber($number);
    check(fixture_data($route,null,$token)['service']==='平信' && call_api($route,[],$token,'POST')[0]===422,'ordinary mail never queries carrier');
}
check(!is_file($root.'/tracking-calls'),'no network transport for ordinary mail');
$setNumber('700012345678');
check(fixture_data($route,null,$token)['service']==='挂号件','postal prefix alone does not match a shorter number');
$setNumber('7000123456789','sf');
check(fixture_data($route,null,$token)['service']==='快递','prefix exclusion specific to China Post');
$setNumber('RA123456789CN');
$insertShare->execute(['root',$row['id'],$participant,'{}']);
check(call_api($route)[0]===401 && call_api($route,null,$otherVerified)[0]===403 && call_api($route,null,$memberToken)[0]===403,'anonymous, unrelated, and unverified readers blocked');
check(call_api($route,[],$aliceToken,'POST')[0]===403,'participant read-only by default');
$cached=fixture_data($route,[],$token,'POST');
check($cached['result']['events'][0]['description']==='测试轨迹' && $cached['updated_at'],'admin refresh stores timestamp and events');
$shared=fixture_data($route,null,$aliceToken);
check(!$shared['can_refresh'] && $shared['updated_at']===$cached['updated_at'] && $shared['result']===$cached['result'],'verified participant reads same cache');
check(call_api($route,[],$token,'POST')[0]===422 && count(file($root.'/tracking-calls'))===1,'repeat refresh and cache reads do not call transport again');
$policy['participant_refresh']=true;
fixture_data('tracking-settings',$policy,$token,'PUT');
$expire=$pdo->prepare('UPDATE postmark_tracking_cache SET attempted=0 WHERE letter_id=?');
$expire->execute([$row['id']]);
file_put_contents($root.'/tracking-fail','1');
check(call_api($route,[],$aliceToken,'POST')[0]===503 && fixture_data($route,null,$aliceToken)['updated_at']===$cached['updated_at'],'failed participant refresh preserves successful cache');
$diagnostics=fixture_data($route,null,$token);
check($diagnostics['last_error']==='provider' && !empty($diagnostics['refresh_after']) && fixture_data($route,null,$aliceToken)['last_error']==='', 'admin failure category and retry time, shared cache remains private');
unlink($root.'/tracking-fail');
foreach (['51tracking','kuaidi100'] as $provider) {
    $policy['provider']=$provider;
    fixture_data('tracking-settings',$policy+['key'=>$secret,'customer'=>'fixture-customer'],$token,'PUT');
    $expire->execute([$row['id']]);
    check(fixture_data($route,[],$aliceToken,'POST')['result']['events'][0]['description']==='测试轨迹','participant refresh with '.$provider);
}
$setNumber('NEW-NUMBER');
check(fixture_data($route,null,$token)['updated_at']===null,'editing number invalidates cache');
$policy['auto_enabled']=true;
fixture_data('tracking-settings',$policy,$token,'PUT');
$runWorker=function()use($root) {
    $p=proc_open([PHP_BINARY,'-d','extension=sodium',$root.'/backend/cli/sync-tracking.php'],[['pipe','r'],['file',$root.'/worker.log','a'],['file',$root.'/worker.log','a']],$pipes,$root);
    fclose($pipes[0]);check(proc_close($p)===0,'one-shot tracking worker exits successfully');
};
$back=fixture_data('letters?id='.$row['id'],$input+['revision'=>$row['revision'],'tracking_number'=>'NEW-NUMBER','return_tracking_number'=>'RETURN-17','return_carrier'=>'ups'],$token,'PUT');
$batchNo='TRACKING-TEST-BATCH';
$pdo->prepare("INSERT INTO postmark_dispatch_batches(batch_no,participant_id,display_name,email,return_address,status,sent_date,tracking_number,public_token) VALUES(?,?,'Fixture','fixture@example.test','Fixture','sent',CURRENT_DATE,'DISPATCH-17',?)")->execute([$batchNo,$participant,bin2hex(random_bytes(16))]);
$insertShare->execute(['root',$back['id'],$participant,'{}']);
$batchRoute='letter-tracking?leg=batch&batch_no='.$batchNo.'&owner=root';
check(call_api($batchRoute,null,$otherVerified)[0]===403,'batch scope rejects unrelated identity');
$runWorker();
check(fixture_data($batchRoute,null,$aliceToken)['number']==='DISPATCH-17' && fixture_data($batchRoute,null,$aliceToken)['updated_at']!==null,'participant can see own automatically tracked batch');
check(fixture_data($route.'&leg=return',null,$token)['carrier']==='UPS' && fixture_data($route.'&leg=return',null,$token)['updated_at']!==null,'separate postal return tracked by worker');
check(fixture_data($route,null,$token)['updated_at']!==null,'background worker populates an unqueried letter');
$count=count(file($root.'/tracking-calls'));
$runWorker();
check(count(file($root.'/tracking-calls'))===$count,'second worker run respects configured interval');
