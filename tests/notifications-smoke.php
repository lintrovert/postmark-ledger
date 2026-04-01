<?php
declare(strict_types=1);
require __DIR__ . '/../backend/lib/notification-language.php';
function verify_notice(bool $ok, string $message): void { if (!$ok) throw new RuntimeException($message); }
foreach (['BG5JOE', 'B1ABC', 'VR2ABC', 'XX9A', 'BM2ABC', 'BN0A', 'BO2A', 'BP0A', 'BQ1A', 'BU2A', 'BV9P', 'BW0A', 'BX2A', 'VR2/K1ABC', 'bg5joe/p'] as $call) verify_notice(notification_language($call) === 'zh', 'Chinese default: ' . $call);
foreach (['K1ABC', 'JA1ABC', 'DL1ABC', 'BY', 'AB1C', ''] as $call) verify_notice(notification_language($call) === 'en', 'English default: ' . $call);
$name = 'qsl_notice_test_' . bin2hex(random_bytes(5)); $remoteName = $name . '_wl'; $root = sys_get_temp_dir() . '/' . $name;
$pdo = new PDO('mysql:host=127.0.0.1;port=3306;charset=utf8mb4', getenv('QSL_TEST_DB_USER') ?: 'root', getenv('QSL_TEST_DB_PASSWORD') ?: '', [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);
$server = null;
function notice_http(string $path, ?array $data = null, string $method = 'GET', bool $authorized = true): array {
    global $port;
    $curl = curl_init('http://127.0.0.1:' . $port . '/backend/api/' . $path);
    curl_setopt_array($curl, [CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 10, CURLOPT_CUSTOMREQUEST => $method, CURLOPT_HTTPHEADER => ['Content-Type: application/json', 'X-Admin-Token: ' . ($authorized ? 'notice-test-token' : '')]]);
    if ($data !== null) curl_setopt($curl, CURLOPT_POSTFIELDS, json_encode($data));
    $body = curl_exec($curl); $code = curl_getinfo($curl, CURLINFO_HTTP_CODE); curl_close($curl);
    return [$code, json_decode((string) $body, true), $body];
}
function notice_messages(): array { global $root; return is_file($root . '/messages') ? file($root . '/messages', FILE_IGNORE_NEW_LINES) : []; }
try {
    foreach ([$name, $remoteName] as $dbName) $pdo->exec('CREATE DATABASE `' . $dbName . '` CHARACTER SET utf8mb4');
    $pdo->exec('USE `' . $remoteName . '`');
    $pdo->exec('CREATE TABLE station_profile (station_id INT PRIMARY KEY,station_callsign VARCHAR(32),oqrs INT)');
    $pdo->exec("INSERT INTO station_profile VALUES (1,'BG5JOE',1),(2,'OTHER',1)");
    $pdo->exec('CREATE TABLE oqrs (id INT AUTO_INCREMENT PRIMARY KEY,`date` DATE,`time` TIME,band VARCHAR(10),mode VARCHAR(12),requestcallsign VARCHAR(32),station_id INT,note TEXT,email TEXT,qslroute VARCHAR(1),status INT,qsoid BIGINT NULL) ENGINE=InnoDB');
    mkdir($root . '/backend/api', 0700, true); mkdir($root . '/backend/lib'); mkdir($root . '/database');
    require __DIR__.'/vault-fixture.php';copy_vault_fixture($root);
    foreach (glob(__DIR__ . '/../database/*.sql') as $file) copy($file, $root . '/database/' . basename($file));
    foreach (glob(__DIR__ . '/../backend/lib/*.php') as $file) copy($file, $root . '/backend/lib/' . basename($file));
    foreach (['cards.php', 'public.php', 'oqrs.php', 'notification-settings.php', 'notifications.php','shipments.php','reply-plans.php'] as $file) copy(__DIR__ . '/../backend/api/' . $file, $root . '/backend/api/' . $file);
    $db = ['host' => '127.0.0.1', 'port' => 3306, 'database' => $name, 'username' => getenv('QSL_TEST_DB_USER') ?: 'root', 'password' => getenv('QSL_TEST_DB_PASSWORD') ?: ''];
    $config = ['db' => $db, 'app' => ['site_name' => 'QSL Test', 'admin_token' => 'notice-test-token'], 'wavelog' => ['callsign' => 'BG5JOE', 'site_url' => 'https://example.test'], 'mail' => ['enabled' => true, 'from_address' => 'fixture@example.test'], 'notifications' => ['enabled' => true]];
    $config['wavelog']['token']='wl2_notice_fixture';
    file_put_contents($root . '/backend/config.php', '<?php return ' . var_export($config, true) . ';');
    file_put_contents($root . '/backend/wavelog-db.config.php', '<?php return ' . var_export(array_replace($db, ['database' => $remoteName]), true) . ';');
    file_put_contents($root . '/backend/oqrs.config.php', '<?php return ' . var_export(['enabled' => true, 'station_ids' => [1], 'database_config' => $root . '/backend/wavelog-db.config.php'], true) . ';');
    file_put_contents($root . '/backend/lib/mailer.php', <<<'PHP'
<?php
class NoticeFixtureMailer {
    public $Mailer = 'smtp', $Subject, $Body, $recipient;
    public function smtpConnect() { if (@file_get_contents(__DIR__ . '/../../mode') === 'connect_fail') throw new RuntimeException('private credential must not leak'); return true; }
    public function addAddress($email) {$this->recipient = $email;}
    public function isHTML($value) {if ($value) throw new RuntimeException('Unexpected HTML');}
    public function send() {file_put_contents(__DIR__ . '/../../messages', json_encode([$this->recipient,$this->Subject,$this->Body]) . "\n", FILE_APPEND); if (@file_get_contents(__DIR__ . '/../../mode') === 'unknown') throw new RuntimeException('ambiguous reply'); return true;}
    public function smtpClose() {}
}
function create_mailer($config) {return new NoticeFixtureMailer();}
function site_mail_config() {return app_config()['mail'];}
require_once __DIR__.'/mail-content.php';
PHP
    );
    $socket = stream_socket_server('tcp://127.0.0.1:0'); $port = (int) substr(strrchr(stream_socket_get_name($socket, false), ':'), 1); fclose($socket);
    $server = proc_open([PHP_BINARY, '-S', '127.0.0.1:' . $port, '-t', $root], [['pipe','r'],['file',$root . '/server.log','a'],['file',$root . '/server.log','a']], $pipes, $root);
    for ($i = 0; $i < 30; $i++) { if (notice_http('notification-settings.php')[0] === 200) break; usleep(100000); }
    $pdo->exec('USE `' . $name . '`');
    verify_notice(notice_http('notification-settings.php', null, 'GET', false)[0] === 401, 'Public template access');
    verify_notice(notice_http('notifications.php?callsign=BG1ABC', null, 'GET', false)[0] === 401, 'Public email access');
    $receipt=notice_http('notification-settings.php?kind=receipt');verify_notice($receipt[0]===200,'Receipt template reads');
    require_once __DIR__.'/../backend/lib/mail-content.php';
    foreach(['zh','en','ja','fr','ru'] as $lang)verify_notice(str_ends_with($receipt[1]['data']['settings']['body_'.$lang],site_mail_footer($lang))&&str_ends_with($receipt[1]['data']['defaults']['body_'.$lang],site_mail_footer($lang)),'Receipt editable/default body footer '.$lang);
    $receiptSettings=$receipt[1]['data']['settings'];verify_notice($receiptSettings['bilingual']===false,'Receipt bilingual default off');$receiptSettings['subject_zh']='{station} 已收到 {callsign}';$receiptSettings['bilingual']=true;
    verify_notice(notice_http('notification-settings.php?kind=receipt',$receiptSettings,'PUT')[0]===200,'Receipt template saves');
    foreach($pdo->query('SELECT language,body FROM qsl_reply_mail_templates') as $row)verify_notice(str_ends_with($row['body'],site_mail_footer($row['language'])),'Receipt persisted footer');
    verify_notice(notice_http('notification-settings.php?kind=receipt')[1]['data']['settings']['bilingual']===true,'Receipt bilingual persists');
    $bad=$receiptSettings;$bad['bilingual']='true';verify_notice(notice_http('notification-settings.php?kind=receipt',$bad,'PUT')[0]===422,'Receipt bilingual boolean required');
    $bad=$receiptSettings;$bad['subject_zh']="bad\r\nBcc: test@example.test";verify_notice(notice_http('notification-settings.php?kind=receipt',$bad,'PUT')[0]===422,'Receipt subject injection rejected');
    $bad=$receiptSettings;$bad['body_zh']='{public_token}';verify_notice(notice_http('notification-settings.php?kind=receipt',$bad,'PUT')[0]===422,'Receipt forbidden variable');
    $settings = notice_http('notification-settings.php')[1]['data']['settings'];
    foreach(['zh','en','ja','fr','ru'] as $lang)verify_notice(str_ends_with($settings['body_'.$lang],site_mail_footer($lang)),'Shipping editable body footer '.$lang);
    verify_notice($settings['bilingual']===false,'Shipping option isolated from receipt');
    $bad=$settings;$bad['bilingual']=1;verify_notice(notice_http('notification-settings.php',$bad,'PUT')[0]===422,'Shipping bilingual boolean required');
    verify_notice($settings['subject_zh']!==$receiptSettings['subject_zh'],'Independent template types');
    foreach (['subject_zh' => "bad\r\nBcc: x@example.test", 'body_en' => '{public_token}', 'body_zh' => '', 'enabled' => 'yes'] as $key => $value) {
        $bad = $settings; $bad[$key] = $value; verify_notice(notice_http('notification-settings.php', $bad, 'PUT')[0] === 422, 'Bad template accepted');
    }
    $request = ['station_id'=>1,'callsign'=>'VR2ABC','date'=>'2026-01-01','time'=>'12:00','band'=>'20m','mode'=>'SSB','qslroute'=>'D','email'=>'visitor@example.test','address'=>'Fixture address','message'=>'Fixture message'];
    verify_notice(notice_http('oqrs.php', $request, 'POST', false)[0] === 200, 'Public request failed');
    $stored = $pdo->query('SELECT * FROM `' . $remoteName . '`.oqrs')->fetch();
    verify_notice(strpos($stored['note'], '[QSL-NOTIFY-LANG:zh]') === 0, 'Automatic language not retained');
    $duplicate = $request; $duplicate['email'] = 'attacker@example.test';
    notice_http('oqrs.php', $duplicate, 'POST', false);
    verify_notice($pdo->query('SELECT email FROM `' . $remoteName . '`.oqrs')->fetchColumn() === $request['email'], 'Duplicate overwrote recipient');
    $matches = notice_http('notifications.php?callsign=VR2ABC');
    verify_notice($matches[0] === 200 && count($matches[1]['data']) === 1 && $matches[1]['data'][0]['language'] === 'zh', 'Request lookup failed');
    $card = ['call_sign'=>'VR2ABC','sent_date'=>'2026-01-01','address'=>'Fixture address','notification'=>['request_id'=>(int)$stored['id'],'email'=>'forged@example.test','language'=>'en']];
    $created = notice_http('cards.php', $card, 'POST');
    verify_notice($created[0] === 201, 'Notified card creation failed: ' . $created[2]);
    $first = $created[1]['data'];
    verify_notice($first['notification_status'] === 'draft' && $first['notification_email'] === $request['email'] && $first['notification_language'] === 'zh', 'Recipient or automatic language incorrect');
    notice_http('cards.php?id=' . $first['id']); notice_http('cards.php?id=' . $first['id'], $card, 'PUT');
    verify_notice(count(notice_messages()) === 0, 'Create/read/edit sent mail before print');
    verify_notice(notice_http('notifications.php', ['action'=>'dispatch','card_id'=>$first['id']], 'POST')[1]['data']['status'] === 'draft', 'Dispatch activated draft');
    verify_notice(notice_http('notifications.php', ['card_id'=>$first['id']], 'POST')[0] === 409, 'Retry activated draft');
    $print = ['action'=>'print','card_ids'=>[$first['id'],$first['id']]];
    verify_notice(notice_http('notifications.php', $print, 'POST')[1]['data'][0]['status'] === 'pending', 'First print failed to queue');
    verify_notice(count(notice_messages()) === 0, 'Queue unexpectedly sent mail');
    verify_notice(notice_http('notifications.php', ['action'=>'dispatch','card_id'=>$first['id']], 'POST')[1]['data']['status'] === 'sent', 'Print dispatch failed');
    notice_http('notifications.php', $print, 'POST');
    notice_http('notifications.php', ['action'=>'dispatch','card_id'=>$first['id']], 'POST');
    notice_http('notifications.php', ['action'=>'send','card_id'=>$first['id']], 'POST');
    verify_notice(count(notice_messages()) === 1, 'Repeated print/send duplicated mail');
    verify_notice((int) $pdo->query('SELECT attempts FROM qsl_card_notifications WHERE card_id=' . (int) $first['id'])->fetchColumn() === 1, 'Repeated operations claimed send again');
    $message = json_decode(notice_messages()[0], true);
    verify_notice(!str_contains($message[2],'--------------------')&&str_ends_with($message[2],'这是一封系统自动发送邮件，如有查询请直接回复邮件。'),'Single-language real transport footer');
    verify_notice($message[0] === $request['email'] && strpos($message[2], '三天内') !== false && strpos($message[2], $first['record_no']) !== false && strpos($message[2], $first['public_token']) === false, 'Template/recipient/token exposure');
    verify_notice(notice_http('cards.php', $card, 'POST')[0] === 422 && (int)$pdo->query('SELECT COUNT(*) FROM qsl_cards')->fetchColumn() === 1, 'Duplicate request did not roll back card');
    $edit = $card; unset($edit['notification']);
    verify_notice(notice_http('cards.php?id=' . $first['id'], $edit, 'PUT')[0] === 200, 'Ordinary edit blocked');
    verify_notice(notice_http('cards.php?id=' . $first['id'], $card, 'PUT')[0] === 422, 'Triggered recipient changed');
    verify_notice(count(notice_messages()) === 1, 'Viewing/editing resent notification');
    verify_notice(notice_http('notifications.php', ['card_id'=>$first['id']], 'POST')[0] === 409, 'Accepted mail resent');
    $public = notice_http('public.php?token=' . $first['public_token'], null, 'GET', false)[2];
    verify_notice(strpos($public, $request['email']) === false && strpos($public, 'notification_') === false, 'Public card exposed notification');
    $wrong = $card; $wrong['call_sign'] = 'K1WRONG'; verify_notice(notice_http('cards.php', $wrong, 'POST')[0] === 422, 'Cross-callsign request accepted');
    $manual = ['call_sign'=>'K1ABC','sent_date'=>'2026-01-01','address'=>'Fixture','notification'=>['email'=>'manual@example.test']];
    $settings['subject_en'] = 'Custom {card_id}'; $settings['body_en'] = 'Hello {callsign}, three days, by {dispatch_by}. 73 {station}';$settings['bilingual']=true;
    verify_notice(notice_http('notification-settings.php', $settings, 'PUT')[0] === 200, 'Custom save failed');
    verify_notice(str_ends_with($pdo->query('SELECT body_en FROM qsl_notification_settings WHERE id=1')->fetchColumn(),site_mail_footer('en')),'Shipping persisted footer');
    $english = notice_http('cards.php', $manual, 'POST')[1]['data'];
    verify_notice(count(notice_messages()) === 1 && $english['notification_status'] === 'draft', 'English creation sent mail');
    verify_notice($pdo->query('SELECT subject FROM qsl_card_notifications WHERE card_id=' . (int) $english['id'])->fetchColumn() === '', 'Template rendered before trigger');
    $settings['subject_en'] = 'Custom updated {card_id}';
    notice_http('notification-settings.php', $settings, 'PUT');
    verify_notice(notice_http('notifications.php', ['action'=>'send','card_id'=>$english['id']], 'POST')[1]['data']['status'] === 'sent', 'Manual send failed');
    verify_notice($english['notification_language'] === 'en' && strpos(json_decode(notice_messages()[1], true)[1], 'Custom updated ') === 0, 'Trigger-time English/custom template failed');
    $paired=json_decode(notice_messages()[1],true)[2];verify_notice(str_contains($paired,"--------------------\n中文")&&substr_count($paired,'这是一封系统自动发送邮件，如有查询请直接回复邮件。')===1,'English transport includes Chinese once');
    $none = $manual; unset($none['notification']); $plain = notice_http('cards.php', $none, 'POST')[1]['data'];
    notice_http('cards.php?id=' . $plain['id'], $manual, 'PUT'); verify_notice(count(notice_messages()) === 2, 'Existing no-email card retroactively notified');
    $changedCall = $none; $changedCall['call_sign'] = 'JA1ABC';
    verify_notice(notice_http('cards.php?id=' . $plain['id'], $changedCall, 'PUT')[0] === 422, 'Changed callsign retained unconfirmed email');
    $changedCall['notification'] = ['email'=>''];
    verify_notice(notice_http('cards.php?id=' . $plain['id'], $changedCall, 'PUT')[0] === 200, 'Draft email clear failed');
    file_put_contents($root . '/mode', 'connect_fail');
    $failed = notice_http('cards.php', $manual, 'POST')[1]['data'];
    $result = notice_http('notifications.php', ['action'=>'send','card_id'=>$failed['id']], 'POST')[1]['data'];
    verify_notice($result['status'] === 'failed' && count(notice_messages()) === 2, 'Connection failure lost card or sent mail');
    notice_http('notifications.php', ['action'=>'print','card_ids'=>[$failed['id']]], 'POST');
    verify_notice(count(notice_messages()) === 2, 'Print retried failed mail');
    verify_notice(strpos(json_encode($failed), 'private credential') === false, 'SMTP error leaked');
    file_put_contents($root . '/mode', '');
    verify_notice(notice_http('notifications.php', ['card_id'=>$failed['id']], 'POST')[1]['data']['status'] === 'sent', 'Failed retry failed');
    file_put_contents($root . '/mode', 'unknown');
    $unknown = notice_http('cards.php', $manual, 'POST')[1]['data'];
    verify_notice(notice_http('notifications.php', ['action'=>'send','card_id'=>$unknown['id']], 'POST')[1]['data']['status'] === 'unknown', 'Uncertain outcome not preserved');
    verify_notice(notice_http('notifications.php', ['card_id'=>$unknown['id']], 'POST')[0] === 409, 'Unconfirmed uncertain retry allowed');
    file_put_contents($root . '/mode', '');
    verify_notice(notice_http('notifications.php', ['card_id'=>$unknown['id'],'confirm_unknown'=>true], 'POST')[1]['data']['status'] === 'sent', 'Confirmed retry failed');
    foreach (['ja','fr','ru'] as $language) {
        $native = $pdo->prepare('INSERT INTO `' . $remoteName . '`.oqrs (`date`,`time`,band,mode,requestcallsign,station_id,email,note,qslroute,status) VALUES (?,?,?,?,?,?,?,?,?,0)');
        $native->execute(['2026-01-01','12:00','20m','SSB','K2ABC',1,'language@example.test','[QSL-NOTIFY-LANG:'.$language."]\n",'D']);
        $translated = $manual; $translated['call_sign'] = 'K2ABC'; $translated['notification'] = ['request_id'=>(int)$pdo->lastInsertId()];
        $entry = notice_http('cards.php', $translated, 'POST')[1]['data'];
        verify_notice($entry['notification_language'] === $language, 'Request language lost');
        $translated['notification'] = ['email'=>'language@example.test'];
        verify_notice(notice_http('cards.php?id='.$entry['id'], $translated, 'PUT')[1]['data']['notification_language'] === $language, 'Draft edit lost request language');
        verify_notice(notice_http('notifications.php', ['action'=>'send','card_id'=>$entry['id']], 'POST')[1]['data']['status'] === 'sent', 'Translated send failed');
        $snapshot = $pdo->query('SELECT language,subject FROM qsl_card_notifications WHERE card_id='.(int)$entry['id'])->fetch();
        verify_notice($snapshot['language'] === $language && $snapshot['subject'] !== '', 'Translated mail snapshot incorrect');
    }
    $settings['enabled'] = false; notice_http('notification-settings.php', $settings, 'PUT');
    $disabled = notice_http('cards.php', $manual, 'POST');
    verify_notice($disabled[0] === 201 && $disabled[1]['data']['notification_status'] === 'draft', 'Disabled notifications blocked draft');
    verify_notice(notice_http('notifications.php', ['action'=>'send','card_id'=>$disabled[1]['data']['id']], 'POST')[0] === 422, 'Disabled mail sent');
    verify_notice(notice_http('cards.php', $none, 'POST')[0] === 201, 'Disabled mail blocked ordinary cards');
    require __DIR__.'/shipment-request-cases.php';
    require __DIR__.'/notification-status-cases.php';
    echo "PASS: automatic language, OQRS recipient protection, create/edit remain draft, first print/manual send, repeated print/send deduplication, custom templates, public privacy, connection failure and uncertain retry, disable switch and unified shipment requests. Isolated local databases and mock mailer only.\n";
} finally {
    if (is_resource($server)) {proc_terminate($server); proc_close($server);}
    foreach ([$name, $remoteName] as $dbName) $pdo->exec('DROP DATABASE IF EXISTS `' . $dbName . '`');
    if (is_dir($root) && strpos(realpath($root), realpath(sys_get_temp_dir()) . DIRECTORY_SEPARATOR . 'qsl_notice_test_') === 0) {
        foreach (new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root, FilesystemIterator::SKIP_DOTS), RecursiveIteratorIterator::CHILD_FIRST) as $item) $item->isDir() ? rmdir($item->getPathname()) : unlink($item->getPathname());
        rmdir($root);
    }
}
