<?php
// Only run within the disposable HTTP fixture used by postmark-smoke.php.
$create=function(string $no)use($pdo): int {
    $q=$pdo->prepare("INSERT INTO postmark_letters(letter_no,institution_name,address,public_token,return_address,notes,visitor_message,sent_date) VALUES(?,'工作台样例局','样例街1号',?,'','','',DATE_SUB(CURRENT_DATE,INTERVAL 60 DAY))");
    $q->execute([$no,bin2hex(random_bytes(16))]);return (int)$pdo->lastInsertId();
};
$l=$create('WORKDESK-1');$p=$create('WORKDESK-2');
$units=[];
foreach ([$l,$p] as $index=>$id) {
    $pdo->prepare("INSERT INTO postmark_pool_items(letter_id,name,quantity) VALUES(?,'卡',1)")->execute([$id]);$item=(int)$pdo->lastInsertId();
    $code='WORKDESK-UNIT-'.$index;
    $pdo->prepare("INSERT INTO postmark_units(letter_id,item_id,code,public_token,origin_status) VALUES(?,?,?,?,?)")->execute([$id,$item,$code,bin2hex(random_bytes(16)),$index?'received':'lost']);
    $units[]=$code;
}
fixture_data('workdesk.php',['action'=>'link','original'=>$units[0],'replacement'=>$units[1]],$token,'POST');
check(call_api('workdesk.php',['action'=>'link','original'=>$units[0],'replacement'=>$units[1]],$token,'POST')[0]===409,'duplicate replacement refused');
$links=fixture_data('workdesk.php?view=replacements',null,$token)['rows'];
check($links[0]['original']===$units[0]&&$links[0]['replacement']===$units[1],'replacement trace across source letters');
$history=fixture_data('workdesk.php?'.http_build_query(['view'=>'history','name'=>'工作台样例局','address'=>'样例街1号']),null,$token)['rows'];
check(count($history)===2,'exact office mailing history');
check(empty(fixture_data('workdesk.php?'.http_build_query(['view'=>'history','name'=>'工作台样例局','address'=>'另一地址']),null,$token)['rows']),'same name with different address isolated');

