<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit(1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/postmark-spb.php';

// Only the aggregate count crosses from the official directory into the demo.
function demo_build_directory(): int {
    spb_install_directory();
    $tmp=tempnam(dirname(POSTMARK_DEMO_DIRECTORY),'demo-catalog-');
    if ($tmp===false) throw new RuntimeException('Private directory unavailable');
    try {
        $db=new PDO('sqlite:'.$tmp,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
        $db->exec('CREATE TABLE offices(id TEXT PRIMARY KEY,name TEXT NOT NULL,region TEXT NOT NULL,address TEXT NOT NULL,postal_code TEXT NOT NULL)');
        $src=new PDO('sqlite:'.SPB_DATABASE,null,null,[PDO::SQLITE_ATTR_OPEN_FLAGS=>PDO::SQLITE_OPEN_READONLY]);
        $count=(int)$src->query('SELECT COUNT(*) FROM offices')->fetchColumn();
        $districts=[];
        foreach (postmark_demo_areas() as $province) {
            foreach ($province['cities'] as $city) {
                foreach ($city['districts'] as $district) {
                    $districts[]=[$province['name'].$city['name'].$district,sprintf('99%04d',count($districts)+1)];
                }
            }
        }
        $insert=$db->prepare('INSERT INTO offices VALUES(?,?,?,?,?)');
        $db->beginTransaction();
        $streets=['样例路','模拟街','展示大道','练习巷'];
        for ($i=0;$i<$count;$i++) {
            [$region,$postal]=$districts[$i%count($districts)];
            $number=intdiv($i,count($districts))+1;
            $street=$streets[($number-1)%count($streets)];
            $insert->execute([bin2hex(random_bytes(16)),'演示'.$street.'第'.$number.'邮政所',
                $region,$region.$street.$number.'号',$postal]);
        }
        $db->commit();
        spb_schema($db);
        $db->exec("INSERT INTO office_meta(id,updated,revision,source_path) SELECT id,0,1,'' FROM offices");
        if ($count!==(int)$db->query('SELECT count(*) FROM office_fts')->fetchColumn()) throw new RuntimeException('Incomplete directory index');
        unset($insert,$db);
        if (!rename($tmp,POSTMARK_DEMO_DIRECTORY)) throw new RuntimeException('Directory publish failed');
        return $count;
    } finally { if (is_file($tmp)) unlink($tmp); }
}

if (($argv[1]??'')==='--refresh-directory') {
    echo 'Synthetic demo offices: ',demo_build_directory(),PHP_EOL;
    exit;
}
if (($argv[1]??'')!=='--create') exit("Use --create with the demo password on stdin, or --refresh-directory.\n");
$password=rtrim((string)fgets(STDIN),"\r\n");
if ($password==='' || strlen($password)>72) throw new InvalidArgumentException('Demo password required');
$pdo=platform_db();
if (strcasecmp(app_config()['app']['admin_username'],'demo')===0 ||
    $pdo->query("SELECT 1 FROM qsl_platform_users WHERE username='demo'")->fetchColumn()) {
    throw new RuntimeException('Username already in use; existing account unchanged');
}
$count=demo_build_directory();
$id=bin2hex(random_bytes(16));
$version=bin2hex(random_bytes(32));
$permissions=json_encode(['cards'=>true,'gallery'=>true,'address'=>true,'notifications'=>false]);
// Provision with an unguessable credential until the isolated data is committed.
$pdo->beginTransaction();
$pdo->prepare("INSERT INTO qsl_platform_users(id,username,display_name,password_hash,install_version,permissions,created_at) VALUES(?,'demo','只读演示',?,?,?,UTC_TIMESTAMP())")
    ->execute([$id,password_hash(bin2hex(random_bytes(32)),PASSWORD_DEFAULT),$version,$permissions]);
platform_audit($pdo,'root','create',$id,['method'=>'admin','status'=>'pending']);
$pdo->commit();
platform_provision($id);
$storage='member_'.$id;
$data=member_connection($GLOBALS['platform_root_config']['db'],$storage);
$data->beginTransaction();
try {
    $letter=$data->prepare('INSERT INTO postmark_letters(letter_no,record_kind,institution_name,postcard_subject,recipient_name,address,requested_postmark,sent_date,returned_date,return_address,notes,visitor_message,public_token) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)');
    $letter->execute(['PM-DEMO-1','postmark','示例邮局','','工作人员','演示市集邮路1号','春日纪念戳','2026-04-01','2026-04-15','示例回邮地址','虚构演示记录','',bin2hex(random_bytes(16))]);
    $pm=(int)$data->lastInsertId();
    $letter->execute(['PC-DEMO-1','postcard','','城市风景','示例收件人','演示市明信片路2号','','2026-04-02',null,'示例回邮地址','虚构演示记录','',bin2hex(random_bytes(16))]);
    $data->prepare("INSERT INTO postmark_pool_plans(letter_id,inventory_closed) VALUES(?,1)")->execute([$pm]);
    $data->prepare("INSERT INTO postmark_pool_items(letter_id,name,stamp_name,quantity,received_quantity) VALUES(?,'戳卡','春日纪念戳',2,2)")->execute([$pm]);
    $item=(int)$data->lastInsertId();
    $person=bin2hex(random_bytes(16));
    $data->prepare("INSERT INTO postmark_pool_members(letter_id,participant_id,email,display_name,return_address) VALUES(?,?,'participant@example.invalid','参与人甲','示例回邮地址')")->execute([$pm,$person]);
    $member=(int)$data->lastInsertId();
    $data->prepare('INSERT INTO postmark_pool_allocations VALUES(?,?,2)')->execute([$member,$item]);
    $data->prepare("INSERT INTO postmark_dispatch_batches(batch_no,participant_id,display_name,email,return_address,public_token) VALUES('DEMO-B1',?,'参与人甲','participant@example.invalid','示例回邮地址',?)")->execute([$person,bin2hex(random_bytes(16))]);
    $batch=(int)$data->lastInsertId();
    $unit=$data->prepare("INSERT INTO postmark_units(letter_id,item_id,member_id,code,public_token,origin_status,received_date) VALUES(?,?,?,?,?,'received','2026-04-15')");
    foreach ([1,2] as $n) {
        $unit->execute([$pm,$item,$member,'DEMO-春日-戳卡-'.$n,bin2hex(random_bytes(16))]);
        if ($n===1) $data->prepare('INSERT INTO postmark_dispatch_entries(unit_id,batch_id) VALUES(?,?)')->execute([(int)$data->lastInsertId(),$batch]);
    }
    $data->commit();
    $hash=password_hash($password,PASSWORD_DEFAULT);
    $pdo->beginTransaction();
    $pdo->prepare('UPDATE '.member_qualified_table($storage,'qsl_admin_accounts').' SET password_hash=? WHERE install_version=?')->execute([$hash,$version]);
    $pdo->prepare("UPDATE qsl_platform_users SET password_hash=? WHERE id=? AND status='active'")->execute([$hash,$id]);
    $pdo->commit();
} catch(Throwable $error) {
    if ($data->inTransaction()) $data->rollBack();
    if ($pdo->inTransaction()) $pdo->rollBack();
    throw $error;
}
echo "Created isolated read-only demo; synthetic offices: $count\n";
