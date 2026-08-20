<?php
declare(strict_types=1);
require_once __DIR__ . '/fixture-password.php';

require __DIR__.'/../backend/lib/schema.php';
require __DIR__.'/../backend/lib/credential-vault.php';
require __DIR__.'/vault-fixture.php';
function recovery_check(bool $ok,string $message): void {if(!$ok)throw new RuntimeException($message);}
$name='qsl_recovery_test_'.bin2hex(random_bytes(5));$root=sys_get_temp_dir().'/'.$name;$server=null;$memberDatabases=[];
$auto=in_array('--auto',$argv,true);
if($auto)$root.=" path & 测试's";
$pdo=new PDO('mysql:host=127.0.0.1;port=3306;charset=utf8mb4',getenv('QSL_TEST_DB_USER')?:'root',getenv('QSL_TEST_DB_PASSWORD')?:'',[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
function recovery_http(string $api,?array $data=null,string $token='',string $method='POST'): array {
 global $port;$curl=curl_init('http://127.0.0.1:'.$port.'/api/'.preg_replace('/\.php(?=\?|$)/','',$api));
 curl_setopt_array($curl,[CURLOPT_RETURNTRANSFER=>true,CURLOPT_TIMEOUT=>10,CURLOPT_CUSTOMREQUEST=>$method,CURLOPT_HTTPHEADER=>['Content-Type: application/json','X-Admin-Token: '.$token]]);
 if($data!==null)curl_setopt($curl,CURLOPT_POSTFIELDS,json_encode($data));
 $body=curl_exec($curl);$status=curl_getinfo($curl,CURLINFO_HTTP_CODE);curl_close($curl);return [$status,json_decode((string)$body,true),(string)$body];
}
function recovery_worker(int $expected=0): array {
 global $root;
 $process=proc_open([PHP_BINARY,$root.'/backend/cli/recovery-mail.php'],[['pipe','r'],['pipe','w'],['file',$root.'/worker.err','a']],$pipes,$root);
 fclose($pipes[0]);$output=stream_get_contents($pipes[1]);fclose($pipes[1]);$exit=proc_close($process);
 recovery_check($exit===$expected,'Worker exit: '.$output.' '.file_get_contents($root.'/worker.err'));
 return json_decode($output,true);
}
function recovery_fresh(string $username,string $email,string $owner='root'): string {
 global $pdo,$root;
 $pdo->exec('DELETE FROM qsl_recovery_limits');
 $pdo->prepare('UPDATE qsl_password_resets SET requested_at=0,window_start=0,requests=0 WHERE owner=?')->execute([$owner]);
 $result=recovery_http('password-reset.php',['action'=>'request','username'=>$username,'email'=>$email]);
 recovery_check($result[0]===200,'Request failed');
 $worker=recovery_worker();recovery_check($worker['sent']>=1,'Code not sent by worker');
 $messages=file($root.'/mail.jsonl',FILE_IGNORE_NEW_LINES|FILE_SKIP_EMPTY_LINES);$mail=json_decode(end($messages),true);
 recovery_check($mail[0]===$email&&preg_match('/(?<=#token=)[A-F0-9]{32}/',$mail[2],$matches)===1,'Wrong mail or missing reset code');
 return $matches[0];
}
function recovery_confirm_http(string $code,string $username='rootadmin',string $email='root@example.test',?string $password=null): array {
 $password ??= fixture_password('reset-default');
 return recovery_http('password-reset.php',['action'=>'confirm','username'=>$username,'email'=>$email,'token'=>$code,'new_password'=>$password,'new_password_confirm'=>$password]);
}
try {
 $pdo->exec('CREATE DATABASE `'.$name.'` CHARACTER SET utf8mb4');$pdo->exec('USE `'.$name.'`');ensure_qsl_schema($pdo,dirname(__DIR__));
 foreach(['backend/api','backend/lib','backend/cli','database'] as $dir){mkdir($root.'/'.$dir,0700,true);foreach(glob(__DIR__.'/../'.$dir.'/*') as $file)if(is_file($file))copy($file,$root.'/'.$dir.'/'.basename($file));}
 mkdir($root.'/public',0700,true);copy(__DIR__.'/../public/index.php',$root.'/public/index.php');copy(__DIR__.'/../dev-router.php',$root.'/dev-router.php');
 copy_vault_fixture($root);vault_initialize($root,$pdo);
 $password=fixture_password('initial-account');$version=bin2hex(random_bytes(32));
 $config=['db'=>['host'=>'127.0.0.1','port'=>3306,'database'=>$name,'username'=>getenv('QSL_TEST_DB_USER')?:'root','password'=>getenv('QSL_TEST_DB_PASSWORD')?:''],
  'app'=>['admin_username'=>'rootadmin','admin_password_hash'=>password_hash($password,PASSWORD_DEFAULT),'auth_version'=>$version,'admin_email'=>'root@example.test','site_name'=>'Recovery Fixture'],
  'mail'=>['enabled'=>true]];
 if(!$auto)$config['app']['recovery_delivery']='manual';
 file_put_contents($root.'/backend/config.php','<?php return '.var_export($config,true).';');
 file_put_contents($root.'/backend/lib/mailer.php','<?php function send_site_mail($to,$subject,$body){file_put_contents(__DIR__."/../../attempts.jsonl","attempt\n",FILE_APPEND);if(is_file(__DIR__."/../../mail-delay"))usleep((int)file_get_contents(__DIR__."/../../mail-delay")*1000);if(is_file(__DIR__."/../../mail-fail"))throw new RuntimeException("fixture");file_put_contents(__DIR__."/../../mail.jsonl",json_encode([$to,$subject,$body])."\n",FILE_APPEND);}');
 $socket=stream_socket_server('tcp://127.0.0.1:0');$port=(int)substr(strrchr(stream_socket_get_name($socket,false),':'),1);fclose($socket);
 $server=proc_open([PHP_BINARY,'-S','127.0.0.1:'.$port,'-t',$root.'/public',$root.'/dev-router.php'],[['pipe','r'],['file',$root.'/server.log','a'],['file',$root.'/server.log','a']],$pipes,$root);fclose($pipes[0]);
 for($i=0;$i<30;$i++){if(recovery_http('site.php',null,'','GET')[0]===200)break;usleep(100000);}
 $login=recovery_http('auth.php',['username'=>'rootadmin','password'=>$password]);recovery_check($login[0]===200,'Root login');$token=$login[1]['data']['token'];
 $request=['action'=>'request','username'=>'rootadmin','email'=>'root@example.test'];
 if($auto){require __DIR__.'/recovery-auto-cases.php';return;}
 $generic=recovery_http('password-reset.php',$request);recovery_check($generic[0]===200,'Unverified response');
 recovery_check((int)$pdo->query('SELECT COUNT(*) FROM qsl_recovery_mail')->fetchColumn()===0,'Unverified account queued mail');
 $pdo->prepare('INSERT INTO admin_email_verifications (install_version,verified_email_hash,verified_at) VALUES (?,?,UTC_TIMESTAMP())')->execute([$version,hash('sha256',$request['email'])]);
 foreach([['username'=>'unknown'],['email'=>'wrong@example.test']] as $override){$result=recovery_http('password-reset.php',array_replace($request,$override));recovery_check($result[0]===$generic[0]&&$result[2]===$generic[2],'Account enumeration response');}
 $queued=recovery_http('password-reset.php?tenant=invalid',$request,'invalid-token');recovery_check($queued[2]===$generic[2],'Tenant/token changed anonymous response');
 $row=$pdo->query('SELECT * FROM qsl_recovery_mail')->fetch();
 recovery_check(strpos($row['envelope'],$request['email'])===false,'Plaintext recipient in outbox');
 $runtime=$root.'/backend/tenant-config/.vault-runtime.php';$savedRuntime=file_get_contents($runtime);chmod($runtime,0600);unlink($runtime);
 try {vault_initialize($root,$pdo);throw new LogicException('Missing runtime key regenerated with queued mail');}
 catch(RuntimeException $error){recovery_check(strpos($error->getMessage(),'加密邮件')!==false,'Wrong missing-key guard');}
 finally {file_put_contents($runtime,$savedRuntime);chmod($runtime,0400);}
 $payload=vault_open('recovery-mail:root:reset:'.$version,$row['envelope'],null,$root);
 preg_match('/(?<=#token=)[A-F0-9]{32}/',$payload['body'],$match);$code=$match[0];
 recovery_check(strpos(json_encode($row),$code)===false,'Code in plaintext queue');
 $beforeHash=$pdo->query('SELECT token_hash FROM qsl_password_resets')->fetchColumn();
 recovery_check(recovery_http('password-reset.php',$request)[2]===$generic[2]&&$pdo->query('SELECT token_hash FROM qsl_password_resets')->fetchColumn()===$beforeHash,'Cooldown replaced code or leaked account');
 recovery_check(recovery_worker()['sent']===1,'Queued send');
 recovery_check(recovery_confirm_http($code,'rootadmin','root@example.test',$password)[0]===422,'Same password accepted');
 $bad=['action'=>'confirm','username'=>'rootadmin','email'=>'root@example.test','token'=>$code,'new_password'=>'short','new_password_confirm'=>'short'];
 foreach(['short','abcdef1','abcdefghijkl','12345678'] as $weak){$bad['new_password']=$bad['new_password_confirm']=$weak;recovery_check(recovery_http('password-reset.php',$bad)[0]===422,'Weak password accepted');}
 $pdo->exec("CREATE TRIGGER recovery_audit_failure BEFORE INSERT ON admin_security_events FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='fixture'");
 recovery_check(recovery_confirm_http($code)[0]===503,'Audit failure accepted password reset');
 recovery_check(password_verify($password,$pdo->query('SELECT password_hash FROM qsl_admin_accounts')->fetchColumn()),'Failed reset changed password');
 $pdo->exec('DROP TRIGGER recovery_audit_failure');
 $pdo->prepare('INSERT INTO admin_login_attempts (client_hash,failures,blocked_until) VALUES (?,5,?) ON DUPLICATE KEY UPDATE failures=5,blocked_until=VALUES(blocked_until)')->execute([hash('sha256','127.0.0.1'.$version),time()+900]);
 $result=recovery_confirm_http(strtolower($code),'rootadmin','root@example.test',fixture_password('changed-account'));recovery_check($result[0]===200&&$result[1]['data']['reauthenticate'],'Valid eight-character reset failed');
 recovery_check(recovery_confirm_http($code)[0]===422,'Reset code replay');
 recovery_check(recovery_http('account.php',null,$token,'GET')[0]===401,'Old root session survived');
 recovery_check((int)$pdo->query('SELECT COUNT(*) FROM admin_sessions')->fetchColumn()===0,'Session cleanup failed');
 recovery_check(recovery_http('auth.php',['username'=>'rootadmin','password'=>$password])[0]===401,'Old password survived');
 $password=fixture_password('changed-account');$token=recovery_http('auth.php',['username'=>'rootadmin','password'=>$password])[1]['data']['token'];
 recovery_check(is_string($token)&&$token!=='','New password login failed');
 recovery_check(recovery_worker()['sent']===1,'Change notice not sent');
 $messages=file($root.'/mail.jsonl',FILE_IGNORE_NEW_LINES|FILE_SKIP_EMPTY_LINES);$notice=json_decode(end($messages),true);
 recovery_check(strpos($notice[2],$password)===false&&strpos($notice[2],'旧会话')!==false,'Unsafe reset notice');
 $code=recovery_fresh('rootadmin','root@example.test');$wrong=str_replace('-','',$code);$wrong[0]=$wrong[0]==='0'?'1':'0';
 for($i=0;$i<5;$i++)recovery_check(recovery_confirm_http($wrong)[0]===422,'Bad code accepted');
 recovery_check(recovery_confirm_http($code)[0]===422,'Five-failure code survived');
 recovery_check(recovery_http('account.php',null,$token,'GET')[0]===200,'Failed reset locked existing session');
 $code=recovery_fresh('rootadmin','root@example.test');$pdo->exec('UPDATE qsl_password_resets SET expires_at=1');recovery_check(recovery_confirm_http($code)[0]===422,'Expired code accepted');
 $old=recovery_fresh('rootadmin','root@example.test');$new=recovery_fresh('rootadmin','root@example.test');recovery_check(recovery_confirm_http($old)[0]===422,'Resend kept old code');
 $pdo->exec('UPDATE qsl_password_resets SET requested_at=0,window_start=UNIX_TIMESTAMP(),requests=5');
 recovery_check(recovery_http('password-reset.php',$request)[2]===$generic[2],'Hourly limit leaked account');
 recovery_check($pdo->query('SELECT token_hash FROM qsl_password_resets')->fetchColumn()===hash('sha256',str_replace('-','',$new)),'Hourly limit replaced code');
 $changedEmail=['action'=>'email','email'=>'changed@example.test','current_password'=>$password];
 recovery_check(recovery_http('account-security.php',$changedEmail,$token)[0]===200,'Change email');
 recovery_check($pdo->query('SELECT token_hash FROM qsl_password_resets')->fetchColumn()===null,'Changed email kept reset code');
 recovery_check(recovery_confirm_http($new)[0]===422,'Previous email code accepted');
 $changedEmail['email']='root@example.test';recovery_http('account-security.php',$changedEmail,$token);
 $pdo->prepare('UPDATE admin_email_verifications SET verified_email_hash=?,verified_at=UTC_TIMESTAMP()')->execute([hash('sha256','root@example.test')]);
 $pdo->exec('DELETE FROM qsl_recovery_limits');$pdo->exec('UPDATE qsl_password_resets SET requested_at=0,window_start=0,requests=0');
 recovery_http('password-reset.php',$request);file_put_contents($root.'/mail-fail','1');
 recovery_check(recovery_worker(1)['failed']===1,'SMTP failure missed');
 recovery_check((int)$pdo->query('SELECT attempts FROM qsl_recovery_mail')->fetchColumn()===1,'Retry attempt missing');
 unlink($root.'/mail-fail');$pdo->exec('UPDATE qsl_recovery_mail SET next_attempt=0');recovery_check(recovery_worker()['sent']===1,'Retry failed');
 $created=recovery_http('platform.php',['action'=>'create','username'=>'member_a','password'=>fixture_password('member'),'email'=>'member@example.test','display_name'=>'测试成员'],$token);
 recovery_check($created[0]===201,'Create member: '.$created[2]);$member=$created[1]['data']['id'];
 $memberRow=$pdo->query('SELECT * FROM qsl_platform_users WHERE id='.$pdo->quote($member))->fetch();$memberDatabases[]=$memberRow['database_name'];
 $memberLogin=recovery_http('auth.php',['username'=>'member_a','password'=>fixture_password('member')]);recovery_check($memberLogin[0]===200,'Member login');$memberToken=$memberLogin[1]['data']['token'];
 $memberDb=member_connection($config['db'],$memberRow['database_name']);
 $memberDb->prepare('INSERT INTO admin_email_verifications (install_version,verified_email_hash,verified_at) VALUES (?,?,UTC_TIMESTAMP())')->execute([$memberRow['install_version'],hash('sha256','member@example.test')]);
 $memberCode=recovery_fresh('member_a','member@example.test',$member);
 recovery_check(recovery_confirm_http($memberCode)[0]===422,'Member code accepted for root');
 $pdo->prepare("UPDATE qsl_platform_users SET status='banned' WHERE id=?")->execute([$member]);
 recovery_check(recovery_confirm_http($memberCode,'member_a','member@example.test')[0]===422,'Banned member recovered');
 recovery_check(recovery_http('password-reset.php',['action'=>'request','username'=>'member_a','email'=>'member@example.test'])[2]===$generic[2],'Ban enumerated');
 $pdo->prepare("UPDATE qsl_platform_users SET status='active' WHERE id=?")->execute([$member]);
 recovery_check(recovery_confirm_http($memberCode,'member_a','member@example.test',fixture_password('reset-member'))[0]===200,'Member reset failed');
 recovery_check(recovery_http('account.php',null,$memberToken,'GET')[0]===401,'Member session survived');
 recovery_check(recovery_http('account.php',null,$token,'GET')[0]===200,'Member reset invalidated root');
 recovery_check(recovery_http('auth.php',['username'=>'member_a','password'=>fixture_password('reset-member')])[0]===200,'Member new password login failed');
 require __DIR__.'/recovery-identifier-cases.php';
 $pdo->exec('DELETE FROM qsl_recovery_limits');
 for($i=0;$i<20;$i++)recovery_check(recovery_http('password-reset.php',array_replace($request,['username'=>'missing_'.$i]))[0]===200,'Client quota early rejection');
 recovery_check(recovery_http('password-reset.php',$request)[0]===429,'Client quota bypass');
 $limits=$pdo->query('SELECT * FROM qsl_recovery_limits')->fetch();recovery_check(strlen($limits['client_hash'])===64&&strpos(json_encode($limits),'127.0.0.1')===false,'Raw IP stored');
 $curl=curl_init('http://127.0.0.1:'.$port.'/backend/cli/recovery-mail.php');curl_setopt($curl,CURLOPT_RETURNTRANSFER,true);curl_exec($curl);recovery_check(curl_getinfo($curl,CURLINFO_HTTP_CODE)===404,'Worker exposed to HTTP');curl_close($curl);
 echo "PASS: isolated root/member recovery, generic responses, encrypted queue, worker/retry, single-use/expiry/resend/failure and request limits, verified-email requirement, changed-email invalidation, ban enforcement, audit rollback, password rotation, session isolation, notice privacy and CLI HTTP denial. Mock mail only.\n";
} finally {
 if($auto&&is_file($root.'/backend/.recovery-worker.php')){
  $pdo->exec('DELETE FROM `'.$name.'`.qsl_recovery_mail');
  $until=microtime(true)+15;
  do{$lock=fopen($root.'/backend/.recovery-worker.php','r');$free=flock($lock,LOCK_EX|LOCK_NB);if($free)flock($lock,LOCK_UN);fclose($lock);if($free)break;usleep(100000);}while(microtime(true)<$until);
  recovery_check($free,'Automatic worker did not finish before cleanup');
 }
 if(is_resource($server)){proc_terminate($server);proc_close($server);}
 foreach($memberDatabases as $database)if(preg_match('/^postmark_u_[a-f0-9]{32}$/D',$database))$pdo->exec('DROP DATABASE IF EXISTS `'.$database.'`');
 $pdo->exec('DROP DATABASE IF EXISTS `'.$name.'`');
 if(is_dir($root)){$files=new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root,FilesystemIterator::SKIP_DOTS),RecursiveIteratorIterator::CHILD_FIRST);foreach($files as $file){@chmod($file->getPathname(),0700);$file->isDir()?rmdir($file->getPathname()):unlink($file->getPathname());}rmdir($root);}
}
