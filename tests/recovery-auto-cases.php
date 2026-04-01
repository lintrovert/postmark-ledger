<?php
declare(strict_types=1);
require_once __DIR__ . '/fixture-password.php';

function recovery_wait(callable $condition,string $message,int $seconds=12): void {
 $until=microtime(true)+$seconds;
 do{if($condition())return;usleep(100000);}while(microtime(true)<$until);
 throw new RuntimeException($message);
}
function recovery_message_count(): int {global $root;return is_file($root.'/mail.jsonl')?count(file($root.'/mail.jsonl',FILE_IGNORE_NEW_LINES|FILE_SKIP_EMPTY_LINES)):0;}
$pdo->prepare('INSERT INTO admin_email_verifications (install_version,verified_email_hash,verified_at) VALUES (?,?,UTC_TIMESTAMP())')->execute([$version,hash('sha256','root@example.test')]);
file_put_contents($root.'/mail-delay','6000');
$start=microtime(true);$sent=recovery_http('password-reset.php',['action'=>'request','identifier'=>'ROOT@EXAMPLE.TEST']);
recovery_check($sent[0]===200,'Automatic request failed: '.$sent[2]);
recovery_check(microtime(true)-$start<5&&recovery_message_count()===0,'HTTP response waited for SMTP');
recovery_wait(static fn()=>recovery_message_count()===1,'No automatic reset email after HTTP client closed');
unlink($root.'/mail-delay');
$mail=json_decode(file($root.'/mail.jsonl',FILE_IGNORE_NEW_LINES)[0],true);preg_match('/[A-F0-9]{4}(?:-[A-F0-9]{4}){7}/',$mail[2],$match);
$reset=recovery_http('password-reset.php',['action'=>'confirm','identifier'=>'rootadmin','code'=>$match[0],'new_password'=>fixture_password('auto-reset'),'new_password_confirm'=>fixture_password('auto-reset')]);
recovery_check($reset[0]===200,'Identifier-only automatic reset failed');
recovery_wait(static fn()=>recovery_message_count()===2,'Change notification was not automatic');
$pdo->exec('UPDATE qsl_password_resets SET requested_at=0,window_start=0,requests=0');$pdo->exec('DELETE FROM qsl_recovery_limits');
file_put_contents($root.'/mail-fail','1');
$sent=recovery_http('password-reset.php',['action'=>'request','identifier'=>'rootadmin']);recovery_check($sent[0]===200,'Retry request failed');
recovery_wait(static fn()=>(int)$pdo->query("SELECT attempts FROM qsl_recovery_mail WHERE kind='reset'")->fetchColumn()===1,'Automatic first attempt missing');
$next=(int)$pdo->query("SELECT next_attempt FROM qsl_recovery_mail WHERE kind='reset'")->fetchColumn();
recovery_check($next>time()+40,'Retry was not scheduled with backoff');
recovery_check(recovery_http('password-reset.php',['action'=>'request','identifier'=>'unknown'])[0]===200,'Concurrent dispatcher rejected');
unlink($root.'/mail-fail');
$realTime=in_array('--real-time',$argv,true);
if(!$realTime)$pdo->exec('UPDATE qsl_recovery_mail SET next_attempt=0');
recovery_wait(static fn()=>recovery_message_count()===3,'Retry did not run without another HTTP request',$realTime?90:12);
recovery_wait(static function()use($root){$h=fopen($root.'/backend/.recovery-worker.php','r');$ok=flock($h,LOCK_EX|LOCK_NB);if($ok)flock($h,LOCK_UN);fclose($h);return $ok;},'Worker did not stop with empty queue');
recovery_check(count(file($root.'/attempts.jsonl',FILE_IGNORE_NEW_LINES))===4,'Duplicate automatic worker sent a duplicate');
recovery_check(glob($root.'/backend/.recovery-start-*.php')===[],'Launch tickets left behind');
$config['app']['recovery_php_cli']=$root.'/missing-php';file_put_contents($root.'/backend/config.php','<?php return '.var_export($config,true).';');
$unavailable=recovery_http('password-reset.php',['action'=>'request','identifier'=>'unknown']);
recovery_check($unavailable[0]===503&&str_contains($unavailable[1]['error'],'自动后台发信'),'Unsupported runtime silently queued');
echo "PASS: automatic background process, response before delayed mail, no browser/cron/manual worker, identifier-only reset+notice, scheduled retry without further HTTP, duplicate-run exclusion, ticket cleanup and explicit unsupported-runtime error. Fixture mail only.\n";
