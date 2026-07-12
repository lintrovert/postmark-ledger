<?php
declare(strict_types=1);
require __DIR__.'/../backend/lib/demo-access.php';
function read_json(): array {return $GLOBALS['demo_test_input'];}
$GLOBALS['platform_tenant']=['id'=>str_repeat('a',32),'username'=>'demo'];
function verify_access(string $route,string $method,bool $expected): void {
    if (postmark_demo_allows($route,$method)!==$expected) throw new RuntimeException("Unexpected $route $method permission");
}
foreach (['GET','POST','PUT','DELETE'] as $method) verify_access('new-feature.php',$method,false);
verify_access('letters.php','GET',true);
verify_access('letters.php','POST',false);
verify_access('account-sessions.php','GET',false);
verify_access('unit-events.php','GET',true);
$_GET['owner']='root';
verify_access('unit-events.php','GET',false);
$_GET=[];
$GLOBALS['demo_test_input']=['action'=>'spb-search'];
verify_access('post-offices.php','POST',true);
$GLOBALS['demo_test_input']=['action'=>'invalid-operation'];
verify_access('post-offices.php','POST',false);
verify_access('auth.php','POST',true);
$_GET['action']='logout';
verify_access('auth.php','POST',true);
$_GET['action']='new-action';
verify_access('auth.php','POST',false);
echo "PASS: demo role permits only reviewed reads and session actions.\n";
