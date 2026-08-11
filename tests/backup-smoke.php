<?php
declare(strict_types=1);
require_once __DIR__ . '/fixture-password.php';

require __DIR__.'/../backend/lib/backup.php';
require_once __DIR__.'/../backend/lib/secure-config.php';
require __DIR__.'/backup-postmark-fixture.php';
$checks=0;
function backup_check(bool $ok,string $label): void {global $checks;if(!$ok)throw new RuntimeException('Test failed: '.$label);$checks++;}
function backup_reject(callable $call,string $code): void {try{$call();}catch(Throwable $error){backup_check($error->getMessage()===$code,'expected '.$code.', got '.get_class($error).': '.$error->getMessage());return;}throw new RuntimeException('Expected rejection: '.$code);}
$name='postmark_backup_test_'.bin2hex(random_bytes(5));$temp=sys_get_temp_dir().'/'.$name;$root=$temp.'/source';$server=null;
$db=['host'=>'127.0.0.1','port'=>(int)(getenv('QSL_TEST_DB_PORT')?:3306),'username'=>getenv('QSL_TEST_DB_USER')?:'root','password'=>getenv('QSL_TEST_DB_PASSWORD')?:''];
$pdo=backup_connection($db);$a=bin2hex(random_bytes(16));$b=bin2hex(random_bytes(16));$databases=[$name,'postmark_u_'.$a,'member_'.$b];
$password=fixture_password('archive');$archive=$temp.'/snapshot.qslbackup';$output=$temp.'/recovered';
function backup_test_rewrite(string $source,string $target,string $password,callable $change): void {
    $writer=new QslBackupWriter($target,$password);
    foreach(backup_records($source,$password) as $record){$record=$change($record);$writer->record($record,$record['type']==='end');}
}
function backup_test_http(int $port,string $path,string $method='GET',?array $body=null): array {
    $curl=curl_init('http://127.0.0.1:'.$port.'/backend/api/'.$path);curl_setopt_array($curl,[CURLOPT_RETURNTRANSFER=>true,CURLOPT_TIMEOUT=>5,CURLOPT_CUSTOMREQUEST=>$method,CURLOPT_HTTPHEADER=>['X-Admin-Token: root-fixture','Content-Type: application/json']]);
    if($body!==null)curl_setopt($curl,CURLOPT_POSTFIELDS,json_encode($body));$result=curl_exec($curl);$code=curl_getinfo($curl,CURLINFO_HTTP_CODE);curl_close($curl);return [$code,json_decode((string)$result,true)];
}
function backup_test_cli(string $root,array $arguments): array {
    $flags=PHP_OS_FAMILY==='Windows'?['-d','extension=php_sodium.dll']:[];
    $process=proc_open(array_merge([PHP_BINARY],$flags,[$root.'/backend/cli/backup.php'],$arguments),[['pipe','r'],['pipe','w'],['pipe','w']],$pipes);
    fclose($pipes[0]);$out=stream_get_contents($pipes[1]);$err=stream_get_contents($pipes[2]);fclose($pipes[1]);fclose($pipes[2]);return [proc_close($process),$out,$err];
}
try {
    backup_reject(fn()=>backup_connection(array_replace($db,['host'=>'example.invalid'])),'BACKUP_LOCAL_DATABASE_REQUIRED');
    foreach(['backend/lib','backend/api','backend/cli','frontend','database'] as $dir)mkdir($root.'/'.$dir,0700,true);
    foreach(['backend/lib','backend/api','backend/cli','database'] as $dir)foreach(glob(__DIR__.'/../'.$dir.'/*') as $file)if(is_file($file))copy($file,$root.'/'.$dir.'/'.basename($file));
    require __DIR__.'/vault-fixture.php';copy_vault_fixture($root);
    $runtime=random_bytes(32);$inviteKey=random_bytes(32);
    file_put_contents($root.'/backend/tenant-config/.vault-runtime.php','<?php return '.var_export(base64_encode($runtime),true).';');
    file_put_contents($root.'/backend/tenant-config/.invite-key.php','<?php return '.var_export(base64_encode($inviteKey),true).';');
    file_put_contents($root.'/backend/install.lock','Fixture installed');file_put_contents($root.'/frontend/config.js','window.QSL_CONFIG = {};');
    $config=['db'=>$db+['database'=>$name],'app'=>['admin_token'=>'root-fixture','admin_username'=>'fixture-admin'],'mail'=>['enabled'=>false,'password'=>fixture_password('sender-mail')]];
    file_put_contents($root.'/backend/config.php',migration_config_code($root.'/backend/config.php',$root,$config,true));
    foreach($databases as $database){if(member_table_prefix($database)==='')$pdo->exec('CREATE DATABASE '.backup_identifier($database).' CHARACTER SET utf8mb4');backup_select_storage($pdo,$name,$database);ensure_qsl_schema($pdo,$root);}
    backup_select_storage($pdo,$name,$name);
    $insert=$pdo->prepare('INSERT INTO qsl_platform_users (id,username,password_hash,display_name,status,database_name,install_version,created_at) VALUES (?,?,?,?,?,?,?,UTC_TIMESTAMP())');
    $insert->execute([$a,'fixture_active',password_hash(fixture_password('member'),PASSWORD_DEFAULT),'参与人甲','active','postmark_u_'.$a,str_repeat('a',64)]);
    $insert->execute([$b,'fixture_deleted',password_hash(fixture_password('member'),PASSWORD_DEFAULT),'参与人乙','deleted','member_'.$b,str_repeat('b',64)]);
    $insert->execute([bin2hex(random_bytes(16)),'fixture_pending',password_hash(fixture_password('member'),PASSWORD_DEFAULT),'待审核成员','pending',null,str_repeat('c',64)]);
    $tenantConfig=['db'=>$db+['database'=>'postmark_u_'.$a],'mail'=>['enabled'=>false,'password'=>fixture_password('tenant-mail')]];
    $tenantPath=$root.'/backend/tenant-config/'.$a.'.php';
    file_put_contents($tenantPath,migration_config_code($tenantPath,$root,$tenantConfig));
    $participant=bin2hex(random_bytes(16));
    $pdo->prepare('INSERT INTO postmark_pool_identities(id,email,claimed_owner) VALUES(?,?,?)')->execute([$participant,'participant@example.test',$a]);
    $code=bin2hex(random_bytes(24));$iv=random_bytes(12);$tag='';$cipher=openssl_encrypt($code,'aes-256-gcm',$inviteKey,OPENSSL_RAW_DATA,$iv,$tag,'qsl-invitation');
    $pdo->prepare('INSERT INTO qsl_platform_invites (token_hash,issuer,expires_at,created_at,code_cipher) VALUES (?,?,DATE_ADD(UTC_TIMESTAMP(),INTERVAL 7 DAY),UTC_TIMESTAMP(),?)')->execute([hash('sha256',$code),$a,base64_encode($iv.$tag.$cipher)]);
    $binary=random_bytes(2*1024*1024)."\x00\xff\r\n'\\";$text="测试地址\nLine 2 ' quotes \\ and UTF-8";
    foreach($databases as $database){
        backup_select_storage($pdo,$name,$database);
        backup_seed_postmark($pdo,$participant,$binary,$text);
        $pdo->prepare('INSERT INTO admin_sessions (token_hash,auth_version,expires_at) VALUES (?,?,DATE_ADD(UTC_TIMESTAMP(),INTERVAL 1 DAY))')->execute([str_repeat('e',64),str_repeat('a',64)]);
        $pdo->prepare('INSERT INTO admin_session_details (token_hash,created_at,last_seen_at,user_agent) VALUES (?,UTC_TIMESTAMP(),UTC_TIMESTAMP(),?)')->execute([str_repeat('e',64),'Backup Fixture Browser']);
        $pdo->prepare('INSERT INTO admin_security_events (install_version,event,created_at) VALUES (?,?,UTC_TIMESTAMP())')->execute([str_repeat('a',64),'login_success']);
        $pdo->prepare('INSERT INTO admin_email_verifications (install_version,verified_email_hash,verified_at,challenge_hash,expires_at) VALUES (?,?,UTC_TIMESTAMP(),?,?)')->execute([str_repeat('a',64),str_repeat('b',64),str_repeat('c',64),time()+600]);
        $pdo->prepare('INSERT INTO qsl_password_resets (owner,install_version,auth_version,email_hash,token_hash,expires_at,requests) VALUES (?,?,?,?,?,?,3)')->execute(['root',str_repeat('a',64),str_repeat('a',64),str_repeat('b',64),str_repeat('c',64),time()+900]);
        $pdo->prepare('INSERT INTO qsl_recovery_mail (owner,kind,install_version,auth_version,email_hash,envelope,expires_at,next_attempt) VALUES (?,?,?,?,?,?,?,0)')->execute(['root','reset',str_repeat('a',64),str_repeat('a',64),str_repeat('b',64),'Fixture encrypted mail',time()+900]);
        if($database==='postmark_u_'.$a)$pdo->exec('ALTER TABLE postmark_units MODIFY origin_status VARCHAR(16) NOT NULL DEFAULT \'pending\' AFTER delivered_date');
    }
    backup_select_storage($pdo,$name,$name);
    foreach(['root',$a,$b] as $owner)$pdo->prepare('INSERT INTO postmark_pool_shares(owner,letter_id,participant_id,payload) VALUES(?,1,?,?)')->execute([$owner,$participant,json_encode(['letter_no'=>'PM-TEST-1','units'=>[['unit_id'=>1,'code'=>'20261101-纪念-戳卡-1']],'can_edit_address'=>false],JSON_UNESCAPED_UNICODE)]);
    $transportKeys=['kuaidi100'=>['key'=>bin2hex(random_bytes(18)),'customer'=>'test-customer']];
    $pdo->prepare("UPDATE postmark_tracking_settings SET provider='kuaidi100',credentials=? WHERE id=1")->execute([vault_seal('tracking-providers',$transportKeys,$root)]);
    $snapshot=backup_postmark_snapshot($pdo,$databases);
    $socket=stream_socket_server('tcp://127.0.0.1:0');$port=(int)substr(strrchr(stream_socket_get_name($socket,false),':'),1);fclose($socket);
    $server=proc_open([PHP_BINARY,'-d','extension=sodium','-S','127.0.0.1:'.$port,'-t',$root],[['pipe','r'],['file',$temp.'/server.log','a'],['file',$temp.'/server.log','a']],$pipes,$root);
    for($i=0;$i<30;$i++){if(backup_test_http($port,'site.php')[0]===200)break;usleep(100000);}
    $lock=new QslOperationsLock($root,true);
    $maintenance=backup_test_http($port,'platform.php','POST',['action'=>'registration','enabled'=>true]);
    backup_check($maintenance[0]===503&&$maintenance[1]['code']==='QSL_MAINTENANCE_BUSY','HTTP maintenance rejects writes');
    backup_reject(fn()=>new QslOperationsLock($root),'QSL_MAINTENANCE_BUSY');unset($lock);
    backup_check(backup_test_http($port,'platform.php')[0]===200,'HTTP recovers after maintenance');
    $lock=new QslOperationsLock($root);backup_reject(fn()=>backup_create($root,$archive,$password),'QSL_MAINTENANCE_BUSY');unset($lock);
    backup_reject(fn()=>backup_create($root,$root.'/bad.qslbackup',$password),'BACKUP_PATH_MUST_BE_OUTSIDE_WEBROOT');
    mkdir($root.'/backend/data',0700);
    require_once __DIR__.'/../backend/lib/postmark-spb.php';
    $directoryDb=new PDO('sqlite:'.$root.'/backend/data/spb-offices.sqlite');
    spb_schema($directoryDb);
    $directoryDb->exec("INSERT INTO offices VALUES('fixture','样例局','地区','街道','012345');
        INSERT INTO edits VALUES('fixture','人工修订','另一街道','012346')");
    unset($directoryDb);
    $report=backup_create($root,$archive,$password);backup_check($report['databases']===3&&$report['rows']>=14,'Complete platform/member backup');
    $raw=file_get_contents($archive);foreach([fixture_password('sender-mail'),fixture_password('tenant-mail'),'participant@example.test',$code,$text] as $secret)backup_check(!str_contains($raw,$secret),'No plaintext in archive');
    $verified=backup_verify($archive,$password,$root);backup_check($verified['rows']===$report['rows'],'Verify row counts');
    $runtimePath=$root.'/backend/tenant-config/.vault-runtime.php';$runtimeFile=file_get_contents($runtimePath);unlink($runtimePath);
    try{backup_check(backup_verify($archive,$password,$root)['rows']===$report['rows'],'Backup independent of installed runtime key');}finally{file_put_contents($runtimePath,$runtimeFile);}
    $keyFile=$temp.'/backup-secret.txt';$cli=backup_test_cli($root,['keygen','--password-file='.$keyFile]);backup_check($cli[0]===0&&is_file($keyFile),'CLI password generation');
    $generated=backup_password($keyFile,$root);backup_check(strlen($generated)===64&&!str_contains($cli[1].$cli[2],$generated),'CLI password not exposed');
    $cli=backup_test_cli($root,['keygen','--password-file='.$keyFile]);backup_check($cli[0]===1&&str_contains($cli[2],'BACKUP_DESTINATION_EXISTS'),'CLI key overwrite refused');
    $cliArchive=$temp.'/cli.qslbackup';$cli=backup_test_cli($root,['create','--file='.$cliArchive,'--password-file='.$keyFile]);backup_check($cli[0]===0,'CLI create: '.$cli[2]);
    // Terminate a separate backup once its encrypted staging file exists.
    $interrupted=$temp.'/interrupted.qslbackup';
    $child=proc_open([PHP_BINARY,'-d','extension=sodium',$root.'/backend/cli/backup.php','create','--file='.$interrupted,'--password-file='.$keyFile],
        [['pipe','r'],['file',$temp.'/interrupt.out','a'],['file',$temp.'/interrupt.err','a']],$pipes,$root);
    fclose($pipes[0]);$deadline=microtime(true)+15;
    while(!glob($interrupted.'.*.partial') && proc_get_status($child)['running'] && microtime(true)<$deadline) usleep(10000);
    $staged=glob($interrupted.'.*.partial');proc_terminate($child);proc_close($child);
    backup_check(count($staged)===1 && !file_exists($interrupted),'killed backup never publishes an incomplete archive');
    foreach($staged as $partial) unlink($partial);
    $cli=backup_test_cli($root,['verify','--file='.$cliArchive,'--password-file='.$keyFile]);backup_check($cli[0]===0&&json_decode($cli[1],true)['databases']===3,'CLI verify');
    $cli=backup_test_cli($root,['restore','--file='.$cliArchive,'--password-file='.$keyFile]);backup_check($cli[0]===1&&str_contains($cli[2],'RESTORE_CONFIRMATION_AND_TARGET_REQUIRED'),'CLI restore requires explicit target/apply');
    backup_check(backup_test_http($port,'../cli/backup.php')[0]===404,'Backup CLI inaccessible over HTTP');
    backup_reject(fn()=>backup_verify($archive,'Wrong passphrase fixture',$root),'BACKUP_PASSWORD_OR_INTEGRITY_FAILED');
    file_put_contents($temp.'/truncated.qslbackup',substr($raw,0,-5));backup_reject(fn()=>backup_verify($temp.'/truncated.qslbackup',$password,$root),'BACKUP_TRUNCATED');
    $raw[100]=chr(ord($raw[100])^1);file_put_contents($temp.'/tampered.qslbackup',$raw);backup_reject(fn()=>backup_verify($temp.'/tampered.qslbackup',$password,$root),'BACKUP_PASSWORD_OR_INTEGRITY_FAILED');unset($raw);
    backup_reject(fn()=>backup_restore($root,$archive,$password,$db,$output),'RESTORE_DATABASE_EXISTS');backup_check(!file_exists($output),'No staging on refusal');
    backup_check(backup_postmark_snapshot($pdo,$databases)===$snapshot,'Existing target data unchanged after refused restore');
    backup_reject(fn()=>backup_create($root,$archive,$password),'BACKUP_DESTINATION_EXISTS');
    $traversal=$temp.'/traversal.qslbackup';backup_test_rewrite($archive,$traversal,$password,static function($record){if($record['type']==='manifest')$record['files'][0]='../escape.php';return $record;});
    backup_reject(fn()=>backup_verify($traversal,$password,$root),'BACKUP_FILE_PATH_INVALID');
    $badKey=$temp.'/bad-key.qslbackup';backup_test_rewrite($archive,$badKey,$password,static function($record){if($record['type']==='file'&&$record['path']==='backend/tenant-config/.vault-runtime.php'){$data='<?php return '.var_export(base64_encode(random_bytes(32)),true).';';$record['data']=base64_encode($data);$record['sha256']=hash('sha256',$data);}return $record;});
    backup_reject(fn()=>backup_verify($badKey,$password,$root),'VAULT_AUTHENTICATION_FAILED');
    $missingKey=$temp.'/missing-key.qslbackup';$writer=new QslBackupWriter($missingKey,$password);
    foreach(backup_records($archive,$password) as $record){
        if($record['type']==='manifest')$record['files']=array_values(array_diff($record['files'],['backend/tenant-config/.vault-runtime.php']));
        if($record['type']==='file'&&$record['path']==='backend/tenant-config/.vault-runtime.php')continue;
        $writer->record($record,$record['type']==='end');
    }unset($writer);
    backup_reject(fn()=>backup_verify($missingKey,$password,$root),'BACKUP_RUNTIME_KEY_MISSING');
    $phpInjection=$temp.'/injected-config.qslbackup';$marker=$temp.'/must-not-execute';
    backup_test_rewrite($archive,$phpInjection,$password,static function($record)use($marker){
        if($record['type']==='file'&&$record['path']==='backend/config.php'){
            $data=str_replace('return vault_open(',"file_put_contents(".var_export($marker,true).",'executed');\nreturn vault_open(",base64_decode($record['data']));
            $record['data']=base64_encode($data);$record['sha256']=hash('sha256',$data);
        }return $record;
    });
    backup_reject(fn()=>backup_verify($phpInjection,$password,$root),'BACKUP_CONFIG_FORMAT_INVALID');
    backup_check(!file_exists($marker),'Archived PHP is inspected without executing');
    $fk=$temp.'/bad-fk.qslbackup';$table='';$columns=[];
    backup_test_rewrite($archive,$fk,$password,static function($record) use(&$table,&$columns){if($record['type']==='table'){$table=$record['table'];$columns=array_column($record['columns'],'name');}if($record['type']==='row'&&$table==='postmark_images')$record['values'][array_search('letter_id',$columns,true)]=base64_encode('99999');return $record;});
    foreach($databases as $database)if(member_table_prefix($database)==='')$pdo->exec('DROP DATABASE '.backup_identifier($database));
    try{backup_restore($root,$fk,$password,$db,$output);throw new RuntimeException('Bad FK restored');}catch(PDOException $error){backup_check($error->getCode()==='23000','Unexpected restore error');}
    foreach($databases as $database){$s=$pdo->prepare('SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?');$s->execute([$database]);backup_check($s->fetchColumn()===false,'Failed restore cleans only fresh schemas');}
    backup_check(!file_exists($output),'Failed restore cleans staging');
    $dispatchFk=$temp.'/bad-dispatch-fk.qslbackup';$table='';$columns=[];
    backup_test_rewrite($archive,$dispatchFk,$password,static function($record)use(&$table,&$columns){
        if($record['type']==='table'){$table=$record['table'];$columns=array_column($record['columns'],'name');}
        if($record['type']==='row'&&$table==='postmark_dispatch_entries')$record['values'][array_search('unit_id',$columns,true)]=base64_encode('99999');return $record;
    });
    try{backup_restore($root,$dispatchFk,$password,$db,$output);throw new RuntimeException('Bad dispatch FK restored');}catch(PDOException $error){backup_check($error->getCode()==='23000','Dispatch relationship integrity enforced');}
    foreach($databases as $database){$s=$pdo->prepare('SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?');$s->execute([$database]);backup_check($s->fetchColumn()===false,'Late failure cleans fresh schemas');}
    backup_check(!file_exists($output),'Late failure cleans staging');
    $crossPort=(int)(getenv('POSTMARK_RESTORE_TEST_PORT')?:0);
    if ($crossPort) {
        $db['port']=$crossPort;$pdo=backup_connection($db);
        echo 'Restore target: '.$pdo->query('SELECT VERSION()')->fetchColumn().PHP_EOL;
    }
    $targetFile=$temp.'/restore-target.json';file_put_contents($targetFile,json_encode($db,JSON_THROW_ON_ERROR));
    $cli=backup_test_cli($root,['restore','--file='.$cliArchive,'--password-file='.$keyFile,'--target-config='.$targetFile,'--files-dir='.$output,'--apply']);
    backup_check($cli[0]===0,'CLI restore: '.$cli[2]);$result=json_decode($cli[1],true);backup_check($result['databases']===3&&$result['physical_databases']===2&&$result['sessions']==='cleared','Restore report');
    foreach($databases as $database){
        backup_select_storage($pdo,$name,$database);
        backup_check($pdo->query('SELECT address FROM postmark_letters WHERE id=1')->fetchColumn()===$text,'UTF-8 address preserved');
        backup_check($pdo->query('SELECT sent_date FROM postmark_letters WHERE id=2')->fetchColumn()===null,'Unsent postcard date preserved');
        backup_check(hash('sha256',$pdo->query('SELECT image_data FROM postmark_images LIMIT 1')->fetchColumn())===hash('sha256',$binary),'Binary image preserved');
        backup_check((int)$pdo->query('SELECT COUNT(*) FROM admin_sessions')->fetchColumn()===0,'Sessions invalidated');
        backup_check((int)$pdo->query('SELECT COUNT(*) FROM admin_session_details')->fetchColumn()===0,'Session metadata not cleared');
        backup_check((int)$pdo->query('SELECT COUNT(*) FROM admin_security_events')->fetchColumn()===1,'Security history not restored');
        $verification=$pdo->query('SELECT * FROM admin_email_verifications')->fetch(PDO::FETCH_ASSOC);
        backup_check($verification['challenge_hash']===null&&(int)$verification['expires_at']===0,'Restored verification code survived');
        backup_check($verification['verified_email_hash']===str_repeat('b',64)&&$verification['verified_at']!==null,'Verified email not preserved');
        $reset=$pdo->query('SELECT * FROM qsl_password_resets')->fetch(PDO::FETCH_ASSOC);
        backup_check($reset['token_hash']===null&&(int)$reset['expires_at']===0&&(int)$reset['requests']===3,'Restored reset token or lost limits');
        backup_check((int)$pdo->query('SELECT COUNT(*) FROM qsl_recovery_mail')->fetchColumn()===0,'Restored mail queue survived');
        $s=$pdo->prepare("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?");$s->execute([member_table_prefix($database)===''?$database:$name,member_table_prefix($database).'postmark_letters']);backup_check((int)$s->fetchColumn()===1000,'Auto increment preserved');
    }
    backup_select_storage($pdo,$name,$name);
    $savedKeys=$pdo->query('SELECT credentials FROM postmark_tracking_settings WHERE id=1')->fetchColumn();
    backup_check(vault_open('tracking-providers',$savedKeys,null,$output)===$transportKeys,'Restored tracking credentials decrypt using restored runtime key');
    $restoredSnapshot=backup_postmark_snapshot($pdo,$databases);
    foreach($snapshot as $database=>$tables)foreach($tables as $table=>$rows)backup_check($restoredSnapshot[$database][$table]===$rows,'Exact round trip: '.$table);
    backup_select_storage($pdo,$name,$name);
    $restored=$output.'/backend/data/spb-offices.sqlite';
    backup_check(spb_catalog_search(['query'=>'012346'],$restored)['matched']===1,'Restored office edit and FTS index');
    $directoryDb=new PDO('sqlite:'.$restored);
    unset($directoryDb);
    $envelope=backup_config_envelope(file_get_contents($output.'/backend/config.php'),'backend/config.php');
    backup_check(vault_open('config:backend/config.php',$envelope,null,$output)===$config,'Restored root config decrypts with restored runtime key');
    $relative='backend/tenant-config/'.$a.'.php';$envelope=backup_config_envelope(file_get_contents($output.'/'.$relative),$relative);
    backup_check(vault_open('config:'.$relative,$envelope,null,$output)===$tenantConfig,'Restored member config decrypts');
    foreach(backup_files($root) as $file=>$bytes)backup_check(file_get_contents($output.'/'.$file)===$bytes,'Configuration exact round trip');
    backup_check((int)$pdo->query("SELECT COUNT(*) FROM qsl_platform_users WHERE status='deleted'")->fetchColumn()===1,'Deleted account retained');
    if ($crossPort) {
        $runtimeConfig=$config;$runtimeConfig['db']['port']=$crossPort;
        file_put_contents($root.'/backend/config.php',migration_config_code($root.'/backend/config.php',$root,$runtimeConfig,true));
    }
    [$status,$view]=backup_test_http($port,'letter-pool.php?letter_id=1');
    backup_check($status===200&&$view['data']['missing_count']===1&&$view['data']['direct_count']===1,'Restored original package reports missing and direct pieces');
    backup_check($view['data']['plan']['codes_printed']===true&&$view['data']['plan']['inventory_closed']===true,'Restored printed codes and completed inventory stay locked');
    $batchToken=$pdo->query('SELECT public_token FROM postmark_dispatch_batches WHERE id=1')->fetchColumn();
    [$status,$view]=backup_test_http($port,'return-public.php?token='.$batchToken);
    backup_check($status===200&&count($view['data']['items'])===2&&$view['data']['count']===2,'Restored cross-letter return package resolves its original QR token');
    backup_check(!str_contains(json_encode($view),$text)&&!str_contains(json_encode($view),'participant@example.test'),'Restored public return QR preserves privacy');
    backup_check(backup_postmark_snapshot($pdo,$databases)===$snapshot,'Restored public reads do not alter business state');
    backup_reject(fn()=>backup_restore($root,$archive,$password,$db,$output),'BACKUP_DESTINATION_EXISTS');
    echo "PASS: $checks encrypted backup / restore checks; root, prefixed member and legacy member, all postmark tables, failure cleanup, keys and security state.\n";
} finally {
    if(is_resource($server)){proc_terminate($server);proc_close($server);}
    foreach($databases as $database)if($database===$name||preg_match('/^postmark_u_[a-f0-9]{32}$/D',$database))$pdo->exec('DROP DATABASE IF EXISTS '.backup_identifier($database));
    if(is_dir($temp)&&backup_inside(realpath($temp),realpath(sys_get_temp_dir()))&&str_starts_with(basename($temp),'postmark_backup_test_')){
        foreach(new RecursiveIteratorIterator(new RecursiveDirectoryIterator($temp,FilesystemIterator::SKIP_DOTS),RecursiveIteratorIterator::CHILD_FIRST) as $file){if($file->isDir())rmdir($file->getPathname());else{@chmod($file->getPathname(),0600);unlink($file->getPathname());}}rmdir($temp);
    }
}
