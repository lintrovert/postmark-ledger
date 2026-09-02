<?php
declare(strict_types=1);
require_once __DIR__ . '/fixture-password.php';

require __DIR__.'/../backend/lib/installer.php';
date_default_timezone_set('Asia/Hong_Kong');
$root=sys_get_temp_dir().'/postmark-test-'.bin2hex(random_bytes(8));
$name='postmark_test_'.bin2hex(random_bytes(6));$server=null;$checks=0;$failure=false;
$pdo=new PDO('mysql:host=127.0.0.1;port='.(int)(getenv('QSL_TEST_DB_PORT')?:3306).';charset=utf8mb4',getenv('QSL_TEST_DB_USER')?:'root',getenv('QSL_TEST_DB_PASSWORD')?:'',[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
function check(bool $ok,string $label): void {global $checks;if(!$ok)throw new RuntimeException($label);$checks++;}
function call_api(string $path,?array $data=null,string $token='',string $method='GET',bool $multipart=false,?string $cookies=null): array {
    global $port;
    $curl=curl_init('http://127.0.0.1:'.$port.'/api/'.preg_replace('/\.php(?=\?|$)/','',$path));
    $headers=['X-Admin-Token: '.$token];if(!$multipart)$headers[]='Content-Type: application/json';
    curl_setopt_array($curl,[CURLOPT_RETURNTRANSFER=>true,CURLOPT_TIMEOUT=>10,CURLOPT_CUSTOMREQUEST=>$method,CURLOPT_HTTPHEADER=>$headers]);
    if($data!==null)curl_setopt($curl,CURLOPT_POSTFIELDS,$multipart?$data:json_encode((object)$data));
    if($cookies!==null)curl_setopt_array($curl,[CURLOPT_COOKIEFILE=>$cookies,CURLOPT_COOKIEJAR=>$cookies]);
    $raw=curl_exec($curl);$status=curl_getinfo($curl,CURLINFO_HTTP_CODE);curl_close($curl);
    return [$status,json_decode((string)$raw,true),$raw];
}
try {
    foreach(['backend/api','backend/cli','backend/lib','backend/data/postcodes','backend/tenant-config','frontend','database','public'] as $dir)mkdir($root.'/'.$dir,0700,true);
    copy(__DIR__.'/../backend/data/spb-areas.json',$root.'/backend/data/spb-areas.json');
    copy(__DIR__.'/../public/index.php',$root.'/public/index.php');copy(__DIR__.'/../dev-router.php',$root.'/dev-router.php');
    foreach(['backend/api/*.php','backend/lib/*.php','backend/data/postcodes/*.json','database/*.sql'] as $glob)foreach(glob(__DIR__.'/../'.$glob) as $file){$relative=substr($glob,0,strrpos($glob,'/')+1).basename($file);copy($file,$root.'/'.$relative);}
    copy(__DIR__.'/tracking-http-fixture.php',$root.'/backend/lib/tracking-http.php');
    copy(__DIR__.'/../backend/cli/sync-tracking.php',$root.'/backend/cli/sync-tracking.php');
    foreach(['super-public.ssh','super-public.pem'] as $file)copy(__DIR__.'/../backend/tenant-config/'.$file,$root.'/backend/tenant-config/'.$file);
    $pdo->exec('CREATE DATABASE `'.$name.'` CHARACTER SET utf8mb4');
    $input=['site_name'=>'Local Postmark Test','db_host'=>'127.0.0.1','db_port'=>getenv('QSL_TEST_DB_PORT')?:'3306','db_name'=>$name,'db_username'=>getenv('QSL_TEST_DB_USER')?:'root','db_password'=>getenv('QSL_TEST_DB_PASSWORD')?:'','admin_username'=>'tester','admin_password'=>fixture_password('owner'),'admin_password_confirm'=>fixture_password('owner')];
    run_install($root,$input);
    check(is_file($root.'/backend/install.lock'),'install lock');
    check(str_contains(file_get_contents($root.'/backend/config.php'),'vault_open('),'config encrypted');
    check(!str_contains(file_get_contents($root.'/backend/config.php'),'Local Postmark Test'),'no plaintext config');
    try{run_install($root,$input);throw new LogicException('Reinstall allowed');}catch(RuntimeException $e){check(str_contains($e->getMessage(),'锁定'),'reinstall blocked');}
    $tables=$pdo->query('SHOW TABLES FROM `'.$name.'`')->fetchAll(PDO::FETCH_COLUMN);
    check(in_array('postmark_letters',$tables,true)&&in_array('postmark_images',$tables,true),'new schema');
    check(!in_array('qsl_cards',$tables,true)&&!in_array('qsl_integrations',$tables,true),'no radio schema');
    $pdo->exec('USE `'.$name.'`');
    $pdo->exec('ALTER TABLE admin_sessions DROP COLUMN idle_timeout');
    // Simulate the previously installed schema; upgrade must preserve custom content and switches.
    $pdo->exec("ALTER TABLE postmark_mail_templates DROP PRIMARY KEY, DROP COLUMN record_kind, ADD PRIMARY KEY(language)");
    $pdo->exec("INSERT INTO postmark_mail_templates(language,subject,body) VALUES('zh','原有自定义主题','原有自定义正文')");
    $pdo->exec('INSERT INTO postmark_settings(id,mail_enabled,bilingual) VALUES(1,0,1)');
    ensure_qsl_schema($pdo,$root);ensure_qsl_schema($pdo,$root);
    check($pdo->query("SELECT subject FROM postmark_mail_templates WHERE record_kind='postmark' AND language='zh'")->fetchColumn()==='原有自定义主题','migration preserves custom template and is repeatable');
    check((int)$pdo->query('SELECT bilingual FROM postmark_settings WHERE id=1')->fetchColumn()===1,'migration preserves switches');
    // Enable only the isolated fixture configuration. This mailer has no network transport.
    $fixtureConfig=install_config($input)['backend'];$fixtureConfig['mail']['enabled']=true;$fixtureConfig['app']['recovery_delivery']='manual';
    file_put_contents($root.'/backend/config.php',migration_config_code($root.'/backend/config.php',$root,$fixtureConfig));
    file_put_contents($root.'/backend/lib/mailer.php', <<<'PHP'
<?php
function site_mail_config(): array {return [];}
function send_site_mail(string $recipient,string $subject,string $body): void {file_put_contents(__DIR__.'/../../verification-body',$body);}
function create_mailer(array $config): object {
    return new class {
        public string $Mailer='smtp',$Subject='',$Body='',$AltBody='';
        public function smtpConnect(): bool {return @file_get_contents(__DIR__.'/../../mail-mode')!=='connect-fail';}
        public function addAddress(string $email): void {}
        public function isHTML(bool $value): void {}
        public function smtpClose(): void {}
        public function send(): bool {
            file_put_contents(__DIR__.'/../../mail-submissions','submitted'.PHP_EOL,FILE_APPEND);
            if(@file_get_contents(__DIR__.'/../../mail-mode')==='uncertain')throw new RuntimeException('fixture uncertainty');
            return true;
        }
    };
}
PHP);
    file_put_contents($root.'/mail-mode','success');
    $socket=stream_socket_server('tcp://127.0.0.1:0');$port=(int)substr(strrchr(stream_socket_get_name($socket,false),':'),1);fclose($socket);
    $server=proc_open([PHP_BINARY,'-d','extension=sodium','-S','127.0.0.1:'.$port,'-t',$root.'/public',$root.'/dev-router.php'],[['pipe','r'],['file',$root.'/server.log','a'],['file',$root.'/server.log','a']],$pipes,$root);
    for($i=0;$i<40;$i++){if(call_api('site.php')[0]===200)break;usleep(100000);}
    check(call_api('letters.php')[0]===401,'anonymous records blocked');
    [$status,$login]=call_api('auth.php',['username'=>'tester','password'=>fixture_password('owner')],'','POST');check($status===200,'login');$token=$login['data']['token'];
    foreach([false,true] as $remember) {
        $jar=$root.'/browser-cookies';
        [$code,$result]=call_api('auth.php',['username'=>'tester','password'=>fixture_password('owner'),'remember_browser'=>$remember],'','POST',false,$jar);
        check($code===200 && !isset($result['data']['token']),'web login issues a cookie');
        $marker=$result['data']['browser_session'];
        $session=fn($action)=>call_api('auth.php?action='.$action,['age_seconds'=>0],$marker,'POST',false,$jar);
        $data=$session('session')[1]['data'];$period=$remember?2592000:3600;
        check($data['idle']===!$remember && abs($data['ttl']-$period)<4,'server lifetime');
        $line=array_values(array_filter(file($jar,FILE_IGNORE_NEW_LINES),fn($line)=>str_contains($line,"\tpostmark_browser_session\t")))[0];
        $fields=explode("\t",$line);
        check(str_starts_with($line,'#HttpOnly_') && ($remember?abs((int)$fields[4]-time()-$period)<5:$fields[4]==='0'),'cookie lifetime');
        check(call_api('site.php?session=1',null,$marker)[0]===401 && call_api('site.php?session=1',null,'','GET',false,$jar)[0]===401,'cookie and browser marker must match');
        $setTtl=$pdo->prepare('UPDATE admin_sessions SET expires_at=TIMESTAMPADD(SECOND,?,UTC_TIMESTAMP()) WHERE token_hash=?');
        $hash=hash('sha256',$fields[6]);$setTtl->execute([120,$hash]);
        check(call_api('account.php',null,$marker,'GET',false,$jar)[0]===200 && $session('session')[1]['data']['ttl']<=120,'background reads do not renew');
        $ttl=$session('activity')[1]['data']['ttl'];
        check($remember?$ttl<=120:$ttl>=3597,'only idle sessions renew on activity');
        if($remember){check($session('logout')[0]===200 && $session('session')[0]===401,'remembered logout');}
        else {$setTtl->execute([-1,$hash]);check($session('activity')[0]===401,'expired session cannot renew');}
    }
    $draft=['record_kind'=>'postmark','institution_name'=>'测试邮局','requested_postmark'=>'纪念邮戳','address'=>'本地测试地址','notification_email'=>'recipient@example.test'];
    require_once __DIR__.'/../backend/lib/postmark-amap.php';
    $officeQuery=['keyword'=>'邮局','city'=>'北京'];
    $spbSearch=['action'=>'spb-search','query'=>'秀山'];
    check(call_api('post-offices.php',$spbSearch,'','POST')[0]===401,'official directory requires login');

    check(call_api('office-directory.php')[0]===401,'directory requires login');
    check(call_api('post-offices.php',$officeQuery,'','POST')[0]===401,'office lookup requires login');
    check(call_api('post-offices.php',null,$token)[0]===405,'office lookup requires explicit request');
    check(call_api('post-offices.php',['keyword'=>''],$token,'POST')[0]===422,'reject empty office lookup before provider request');
    check(call_api('post-offices.php',$officeQuery,$token,'POST')[0]===502,'unconfigured isolated provider is recoverable');
    $fixture=['id'=>'A','name'=>'和平邮政所','pname'=>'北京市','cityname'=>'北京市','adname'=>'西城区','address'=>'西城区甲街1号','location'=>'116.4,39.9','adcode'=>'110102'];
    $officeRows=postmark_amap_results(['status'=>'1','pois'=>[$fixture+['postcode'=>'010001'],array_merge($fixture,['postcode'=>[],'location'=>[]])]]);
    check(count($officeRows)===2 && $officeRows[0]['address']==='北京市西城区甲街1号' && $officeRows[0]['postal_code']==='010001','office candidates preserve names, address and leading zero');
    check($officeRows[1]['postal_code']==='100032' && $officeRows[1]['postal_source']==='district' && $officeRows[1]['location']==='','district reference replaces missing office postcode');
    check(postmark_office_postcode('','999999','内蒙古自治区','呼和浩特市','某新区')['postal_code']==='010000','city fallback retains leading zero');
    check(postmark_address_postcode('朝阳区人民路')['postal_code']==='','ambiguous district needs user input');
    check(postmark_address_postcode('四川省成都市武侯区人民路')['postal_area']==='武侯区','manual address matches most specific district');
    check(call_api('post-offices.php',['action'=>'regional-postcode','address'=>'北京市西城区甲街'],$token,'POST')[1]['data']['postal_code']==='100032','manual address can be looked up offline');
    $draft['destination_scope']='domestic';
    $draft['address']='北京市西城区本地测试地址';
    [$status,$result]=call_api('letters.php',$draft,$token,'POST');check($status===201,'create postmark');$letter=$result['data'];
    check($letter['recipient_name']==='工作人员' && $letter['postal_code']==='100032','domestic postmark saved with recipient and district postcode');
    check(str_starts_with($letter['letter_no'],'PM-')&&$letter['status']==='pending','postmark number and status');
    $qr='letter-receive.php?token='.$letter['public_token'];
    check(call_api('letter-public.php?token='.$letter['public_token'])[0]===404,'postmark cannot be confirmed publicly');
    check(call_api($qr)[0]===401,'postmark recovery requires login');
    check(call_api($qr,null,$token)[1]['data']['returned_date']===null,'scan GET does not change state');
    check(call_api($qr,['revision'=>$letter['revision'],'returned_date'=>date('Y-m-d')],$token,'POST')[0]===422,'cannot return before dispatch');
    $draft['sent_date']=date('Y-m-d');$draft['revision']=$letter['revision'];
    [$status,$result]=call_api('letters.php?id='.$letter['id'],$draft,$token,'PUT');check($status===200,'dispatch');$letter=$result['data'];
    check(call_api('letters.php?id='.$letter['id'],$draft,$token,'PUT')[0]===409,'stale update blocked');
    [$status,$result]=call_api($qr,['revision'=>$letter['revision'],'returned_date'=>date('Y-m-d')],$token,'POST');check($status===200&&$result['data']['status']==='returned','owner recovery');$revision=$result['data']['revision'];
    check(call_api($qr,['revision'=>1,'returned_date'=>'2001-01-01'],$token,'POST')[1]['data']['revision']===$revision,'repeat recovery idempotent');
    $image=imagecreatetruecolor(80,60);imagefill($image,0,0,imagecolorallocate($image,80,160,230));imagepng($image,$root.'/image.png');imagedestroy($image);
    [$status,$result]=call_api('letter-images.php?letter_id='.$letter['id'],['image'=>new CURLFile($root.'/image.png','image/png','image.png')],$token,'POST',true);check($status===201,'recovered image upload');$imageId=$result['data']['id'];
    check(call_api('letter-images.php?id='.$imageId)[0]===401,'private image protected');
    check(call_api('letter-images.php?id='.$imageId,null,$token)[0]===200,'image read');
    check(count(call_api('letter-images.php?gallery=1',null,$token)[1]['data']['rows'])===1,'gallery contains returned letter');
    $pc=['record_kind'=>'postcard','institution_name'=>'测试收件人','postcard_subject'=>'城市明信片','address'=>'私密地址','return_address'=>'回邮地址','notification_email'=>'recipient@example.test'];
    [$status,$result]=call_api('letters.php',$pc,$token,'POST');check($status===201,'create postcard');$card=$result['data'];$public='letter-public.php?token='.$card['public_token'];
    check(call_api($public,[], '', 'POST')[0]===422,'cannot confirm unsent postcard');
    $pc['sent_date']=date('Y-m-d');$pc['revision']=$card['revision'];[$status,$result]=call_api('letters.php?id='.$card['id'],$pc,$token,'PUT');check($status===200,'postcard dispatch');$card=$result['data'];
    $view=call_api($public)[1]['data'];check(!isset($view['address'],$view['notification_email'])&&!isset($view['return_address']),'public privacy before delivery');
    [$status,$result]=call_api($public,['message'=>'谢谢'],'','POST');check($status===200&&$result['data']['delivered_date']===date('Y-m-d')&&$result['data']['return_address']==='回邮地址','postcard public confirmation');
    check(call_api($public,['message'=>'覆盖'],'','POST')[1]['data']['visitor_message']==='谢谢','duplicate signature immutable');
    check(call_api('letter-receive.php?token='.$card['public_token'],null,$token)[0]===404,'postcard not owner recovery');
    $invalid=$draft;$invalid['sent_date']='2099-01-01';unset($invalid['revision']);check(call_api('letters.php',$invalid,$token,'POST')[0]===422,'future dispatch rejected');
    $print=call_api('letters.php?view=print',null,$token);check($print[0]===200&&count($print[1]['data']['cards'])===2,'print data');
    check($pdo->query('SELECT COUNT(*) FROM `'.$name.'`.postmark_notifications')->fetchColumn()==0,'create and preview do not notify');
    check(call_api('letter-mail.php',['action'=>'print','letter_ids'=>[$letter['id']]],$token,'POST')[0]===422,'disabled notifications not sent');
    check(call_api('letter-mail-settings.php',null,$token)[0]===200,'template editor');
    check(call_api('letter-mail-settings.php?kind=bad',null,$token)[0]===422,'invalid template kind rejected');
    check(call_api('letter-mail-settings.php?kind[]=postcard',null,$token)[0]===422,'array template kind rejected');
    check(call_api('letter-mail-settings.php?kind=postmark',null,$token)[0]===422,'obsolete recipient template unavailable');
    $poolSettings=call_api('letter-mail-settings.php?kind=pool_return',null,$token)[1]['data']['defaults'];
    $pcSettings=call_api('letter-mail-settings.php?kind=postcard',null,$token)[1]['data']['defaults'];
    check(str_contains($poolSettings['body_zh'],'{participant}')&&str_contains($pcSettings['body_zh'],'签收后显示回邮地址'),'templates match participant and postcard flows');
    $poolSettings['enabled']=true;$poolSettings['bilingual']=true;$poolSettings['subject_zh']='参与回收 {letter_no}';
    check(call_api('letter-mail-settings.php?kind=pool_return',$poolSettings,$token,'PUT')[0]===200,'save participant template');
    $pcSettings['enabled']=true;$pcSettings['bilingual']=true;$pcSettings['subject_zh']='明信片测试 {letter_no}';
    check(call_api('letter-mail-settings.php?kind=postcard',$pcSettings,$token,'PUT')[0]===200,'save postcard template');
    check(call_api('letter-mail-settings.php?kind=pool_return',null,$token)[1]['data']['settings']['subject_zh']==='参与回收 {letter_no}','templates isolated');
    $bad=$pcSettings;$bad['body_zh']='{participant}';check(call_api('letter-mail-settings.php?kind=postcard',$bad,$token,'PUT')[0]===422,'wrong flow variable rejected');
    foreach(['print','send','dispatch','retry'] as $action)check(call_api('letter-mail.php',['action'=>$action,'letter_id'=>$letter['id'],'letter_ids'=>[$letter['id']],'confirm_unknown'=>true],$token,'POST')[0]===422,'postmark recipient mail blocked: '.$action);
    $queued=call_api('letter-mail.php',['action'=>'print','letter_ids'=>[$card['id']]],$token,'POST');
    check($queued[0]===200&&$queued[1]['data'][0]['status']==='pending','first postcard print queues');
    check(!is_file($root.'/mail-submissions'),'queue does not submit');
    $snapshot=$pdo->query('SELECT subject,body FROM postmark_notifications')->fetch(PDO::FETCH_ASSOC);
    check(str_starts_with($snapshot['subject'],'明信片测试 PC-')&&str_contains($snapshot['body'],'English'),'postcard template and bilingual snapshot');
    call_api('letter-mail.php',['action'=>'print','letter_ids'=>[$card['id']]],$token,'POST');
    check((int)$pdo->query('SELECT COUNT(*) FROM postmark_notifications')->fetchColumn()===1,'reprint queues only once');
    file_put_contents($root.'/mail-mode','connect-fail');
    check(call_api('letter-mail.php',['action'=>'send','letter_id'=>$card['id']],$token,'POST')[1]['data']['status']==='failed','manual postcard connection failure');
    file_put_contents($root.'/mail-mode','uncertain');
    check(call_api('letter-mail.php',['action'=>'retry','letter_id'=>$card['id']],$token,'POST')[1]['data']['status']==='unknown','uncertain submission protected');
    check(call_api('letter-mail.php',['action'=>'retry','letter_id'=>$card['id']],$token,'POST')[0]===409,'uncertain retry requires confirmation');
    file_put_contents($root.'/mail-mode','success');
    check(call_api('letter-mail.php',['action'=>'retry','letter_id'=>$card['id'],'confirm_unknown'=>true],$token,'POST')[1]['data']['status']==='sent','confirmed retry');
    call_api('letter-mail.php',['action'=>'send','letter_id'=>$card['id']],$token,'POST');
    call_api('letter-mail.php',['action'=>'dispatch','letter_id'=>$card['id']],$token,'POST');
    check(count(file($root.'/mail-submissions'))===2,'manual send and dispatch are idempotent');
    check(call_api('account.php',['return_address'=>'默认回邮地址'],$token,'PUT')[0]===200,'account return address');
    [$status,$created]=call_api('platform.php',['action'=>'create','username'=>'membertest','display_name'=>'集邮成员','password'=>fixture_password('participant'),'email'=>''],$token,'POST');
    check($status===201,'member provisioning');$memberId=$created['data']['id'];$memberStorage=$pdo->query('SELECT database_name FROM '.chr(96).$name.chr(96).'.qsl_platform_users WHERE id='.$pdo->quote($memberId))->fetchColumn();
    check($memberStorage==='member_'.$memberId,'member uses same-schema table storage');
    $physical=member_table_prefix($memberStorage).'postmark_letters';
    $proof=$pdo->prepare('SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?');
    $proof->execute([$name,$physical]);check((int)$proof->fetchColumn()===1,'member letter table created inside root database');
    $memberLogin=call_api('auth.php',['username'=>'membertest','password'=>fixture_password('participant')],'','POST');check($memberLogin[0]===200,'member login');$memberToken=$memberLogin[1]['data']['token'];
    $memberWeb=call_api('auth.php',['username'=>'membertest','password'=>fixture_password('participant'),'remember_browser'=>true],'','POST',false,$jar)[1]['data']['browser_session'];
    $memberSite=call_api('site.php?session=1',null,$memberWeb,'GET',false,$jar);
    check($memberSite[0]===200 && $memberSite[1]['data']['tenant_id']===substr($memberToken,0,32),'remembered member routes to its own database');
    check(call_api('auth.php?action=logout',[],$memberWeb,'POST',false,$jar)[0]===200,'member cookie logout');
    check(call_api($qr,null,$memberToken)[0]===404,'cross-account recovery blocked');
    check(call_api('letter-images.php?id='.$imageId,null,$memberToken)[0]===404,'cross-account image blocked');
    check(call_api('letters.php',null,$memberToken)[1]['data']===[],'member data isolated');
    $book = ['action'=>'address-book'];
    check(call_api('post-offices.php',$book,'','POST')[0]===401,'address book requires login');
    check(call_api('post-offices.php',$book,$memberToken,'POST')[1]['data']['rows']===[],'member cannot browse root office addresses');
    $pdo->prepare('UPDATE qsl_platform_users SET permissions=? WHERE id=?')->execute([json_encode(['cards'=>false,'gallery'=>false,'notifications'=>false,'address'=>false]),$memberId]);
    foreach(['letters.php','letter-images.php?gallery=1','letter-mail-settings.php','settings.php'] as $endpoint)check(call_api($endpoint,null,$memberToken)[0]===403,'clean route enforces member feature permission: '.$endpoint);
    check(call_api('account.php',['return_address'=>'blocked'],$memberToken,'PUT')[0]===403,'clean route enforces address edit permission');
    check(call_api('post-offices.php',$book,$memberToken,'POST')[0]===403,'address book respects cards permission');
    $pdo->prepare('UPDATE qsl_platform_users SET permissions=NULL WHERE id=?')->execute([$memberId]);
    check(call_api('platform-audit.php',null,$token)[0]===200,'display-name audit query');
    check(call_api('appearance.php',['site_url'=>'https://mail-fixture.example/'],$token,'PUT')[1]['data']['site_url']==='https://mail-fixture.example','root configures canonical origin');
    check(call_api('appearance.php',['site_url'=>'https://wrong.example/path'],$token,'PUT')[0]===422,'canonical origin rejects paths');
    check(call_api('appearance.php',['site_url'=>'https://wrong.example'],$memberToken,'PUT')[0]===403,'non-admin cannot change origin');
    require __DIR__.'/postmark-unit-cases.php';
    require __DIR__.'/postmark-list-cases.php';
    require __DIR__.'/postmark-gallery-cases.php';
    require __DIR__.'/postmark-dispatch-cases.php';
    require __DIR__.'/postmark-print-cases.php';
    require __DIR__.'/postmark-participant-cases.php';
    require __DIR__.'/postmark-tracking-cases.php';
    require __DIR__.'/postmark-atlas-cases.php';
    require __DIR__.'/postmark-workdesk-cases.php';
    foreach(['late','missing','pack','ship'] as $kind) {
        $todo=fixture_data('workdesk.php?view=tasks&kind='.$kind,null,$token);
        check(is_array($todo['rows']),'workdesk '.$kind);
    }
    $preset=['name'=>'预设邮局','address'=>'演示街9号','postal_code'=>'012345','recipient'=>'工作人员','notes'=>'背面加盖','longitude'=>'116.1','latitude'=>'39.2'];
    fixture_data('workdesk.php',$preset+['action'=>'favorite'],$token,'POST');
    $favorite=fixture_data('workdesk.php?view=presets',null,$token)['rows'][0];
    check($favorite['postal_code']==='012345','favorite preserves leading zero');
    check(fixture_data('workdesk.php?view=presets',null,$aliceToken)['rows']===[],'private presets per member');
    fixture_data('workdesk.php',['action'=>'unfavorite','id'=>$favorite['id'],'revision'=>$favorite['revision']],$token,'POST');
    $officeName='历史测试邮局%_';
    $officeInsert=$pdo->prepare("INSERT INTO postmark_letters(letter_no,record_kind,institution_name,address,postal_code,return_address,notes,visitor_message,public_token) VALUES(?,?,?,?,?,'','','',?)");
    $addOffice=function(string $kind,string $address,string $postal)use($officeInsert,$officeName){
        $officeInsert->execute([bin2hex(random_bytes(12)),$kind,$officeName,$address,$postal,bin2hex(random_bytes(16))]);
    };
    for($n=1;$n<=11;$n++) $addOffice('postmark','地址簿测试街'.$n.'号','010001');
    $addOffice('postmark','地址簿测试街1号','010002');
    $addOffice('postmark','地址簿测试街1号','');
    $addOffice('postmark','','999999');
    $addOffice('postcard','私人收件地址','999999');
    $searchBook=fn($q,$page=1)=>call_api('post-offices.php',['action'=>'address-book','query'=>$q,'page'=>$page],$token,'POST');
    [$status,$result]=$searchBook($officeName);
    $firstPage=$result['data'];
    check($status===200 && count($firstPage['rows'])===10 && $firstPage['has_more'],'saved offices paginate with a bounded response');
    check($firstPage['rows'][0]===['name'=>$officeName,'address'=>'地址簿测试街1号','postal_code'=>'010002'],'newest use first and latest available postcode; allowlisted fields only');
    $lastPage=$searchBook($officeName,2)[1]['data'];
    check(count($lastPage['rows'])===1 && !$lastPage['has_more'] && $lastPage['rows'][0]['address']==='地址簿测试街2号','same-name branches remain distinct; repeated addresses deduplicated');
    check($searchBook('私人收件地址')[1]['data']['rows']===[],'postcard addresses excluded');
    check($searchBook('历史测试邮局%_ZZ')[1]['data']['rows']===[] && $searchBook('地址簿测试街11')[1]['data']['rows'][0]['postal_code']==='010001','address book keyword search');
    check($searchBook('010002')[1]['data']['rows'][0]['name']===$officeName,'saved postcode searchable');
    check($searchBook('',0)[0]===422 && $searchBook([],1)[0]===422,'address book validates query and page');
    fixture_data('password-reset.php',['action'=>'request','identifier'=>'alicefixture'],'','POST');
    $queue=$pdo->query("SELECT * FROM qsl_recovery_mail WHERE kind='reset'")->fetch(PDO::FETCH_ASSOC);
    check((bool)$queue,'recovery link queued in isolated mailer');
    $envelope=vault_open('recovery-mail:'.$queue['owner'].':reset:'.$queue['install_version'],$queue['envelope'],null,$root);
    preg_match('~https://mail-fixture\.example/password-reset#token=([A-F0-9]{32})&account=alicefixture~',$envelope['body'],$reset);
    check(isset($reset[1]),'reset email contains canonical link');
    $change=['action'=>'confirm','identifier'=>'alicefixture','token'=>$reset[1],'new_password'=>fixture_password('reset-owner'),'new_password_confirm'=>fixture_password('reset-owner')];
    check(fixture_data('password-reset.php',$change,'','POST')['reauthenticate'],'link changes password');
    check(call_api('password-reset.php',$change,'','POST')[0]===422,'reset link cannot be reused');
    check(call_api('account.php',null,$aliceToken)[0]===401,'reset revokes old sessions');
    $memberId=explode('.',$aliceToken)[0];
    fixture_data('platform.php',['action'=>'permissions','id'=>$memberId,'permissions'=>['remove_records'=>false,'send_parcels'=>false,'print_labels'=>false,'export_records'=>false,'receive_units'=>false]],$token,'POST');
    $limited=fixture_data('auth.php',['username'=>'alicefixture','password'=>$change['new_password']??$change['password']],'','POST')['token'];
    foreach([['letters.php?view=export','GET'],['letters.php?view=print','GET'],['letters.php?id=1','DELETE'],['unit-receive.php','POST'],['dispatch.php?id=1','PUT']] as [$path,$method]) {
        check(call_api($path,$method==='GET'?null:[],$limited,$method)[0]===403,'granular permission '.$path);
    }
    $invite=fixture_data('platform.php',['action'=>'invite'],$token,'POST',201);
    check(preg_match('/^[a-f0-9]{8}$/D',$invite['code'])===1 && !ctype_digit($invite['code']),'new invitation has eight hexadecimal characters including a letter');
    echo "PASS: $checks local installation / workflow / security checks\n";
} catch(Throwable $e) {
    $failure=true;fwrite(STDERR,$e->getMessage()."\n");if(is_file($root.'/server.log'))fwrite(STDERR,substr(file_get_contents($root.'/server.log'),-6000));
} finally {
    if(is_resource($server)){proc_terminate($server);proc_close($server);}
    if(preg_match('/^postmark_test_[a-f0-9]{12}$/D',$name))$pdo->exec('DROP DATABASE IF EXISTS `'.$name.'`');
    if(is_dir($root)){foreach(new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root,FilesystemIterator::SKIP_DOTS),RecursiveIteratorIterator::CHILD_FIRST) as $file){if($file->isDir())rmdir($file->getPathname());else {chmod($file->getPathname(),0600);unlink($file->getPathname());}}rmdir($root);}
}
if($failure)exit(1);
