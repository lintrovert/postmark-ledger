<?php
declare(strict_types=1);
require __DIR__.'/../backend/lib/wavelog-database.php';
require __DIR__.'/../backend/lib/schema.php';
require __DIR__.'/../backend/lib/wavelog-receipt.php';
function app_config(): array {return $GLOBALS['fixtureConfig'];}
function perf_check(bool $ok,string $message): void {if(!$ok)throw new RuntimeException($message);}
class PerfPDO extends PDO {
    public int $prepared=0;
    public function prepare(string $query,array $options=[]): PDOStatement|false {$this->prepared++;return parent::prepare($query,$options);}
}
$name='qsl_perf_'.bin2hex(random_bytes(5));$localName=$name.'_local';$root=sys_get_temp_dir().'/'.$name;
$db=['host'=>'127.0.0.1','port'=>3306,'database'=>$name,'username'=>getenv('QSL_TEST_DB_USER')?:'root','password'=>getenv('QSL_TEST_DB_PASSWORD')?:''];
$pdo=new PerfPDO('mysql:host=127.0.0.1;charset=utf8mb4',$db['username'],$db['password'],[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC,PDO::ATTR_EMULATE_PREPARES=>false]);
try {
    mkdir($root.'/backend/tenant-config',0700,true);
    file_put_contents($root.'/backend/tenant-config/.vault-runtime.php','<?php return '.var_export(base64_encode(random_bytes(32)),true).';');
    qsl_cache_write('fixture','owner-a',['private'=>'private-fixture-only'],10,$root);
    perf_check(qsl_cache_read('fixture','owner-a',$root)['data']['private']==='private-fixture-only','Encrypted cache roundtrip');
    $path=qsl_cache_path('fixture','owner-a',$root);$cipher=file_get_contents($path);
    perf_check(!str_contains($cipher,'private-fixture-only'),'Cache plaintext leakage');
    perf_check(qsl_cache_read('fixture','owner-b',$root)===null,'Cache key isolation');
    file_put_contents(qsl_cache_path('fixture','owner-b',$root),$cipher);perf_check(qsl_cache_read('fixture','owner-b',$root)===null,'Ciphertext transplant rejected');
    $cipher[2]=$cipher[2]==='A'?'B':'A';file_put_contents($path,$cipher);perf_check(qsl_cache_read('fixture','owner-a',$root)===null,'Tampered cache falls back');
    $expired=vault_encrypt_bytes(json_encode(['created'=>time()-20,'expires'=>time()-10,'data'=>['private'=>'expired']]),vault_runtime_key($root),'qsl-cache:v1:fixture:'.hash('sha256','owner-a'));
    file_put_contents($path,$expired);perf_check(qsl_cache_read('fixture','owner-a',$root)===null,'Expiry enforced');
    qsl_cache_write('fixture','too-large',['value'=>str_repeat('x',5*1024*1024)],10,$root);
    perf_check(qsl_cache_read('fixture','too-large',$root)===null,'Oversized entry not cached');
    for($i=0;$i<260;$i++)qsl_cache_write('fixture','limit-'.$i,['value'=>$i],10,$root);
    perf_check(count(glob($root.'/backend/cache/*.cache'))===256,'Cache file cap enforced');
    foreach([$name,$localName] as $database)$pdo->exec('CREATE DATABASE `'.$database.'` CHARACTER SET utf8mb4');
    $pdo->exec('USE `'.$name.'`');
    $pdo->exec('CREATE TABLE TABLE_HRD_CONTACTS_V01(COL_PRIMARY_KEY INT PRIMARY KEY,station_id INT,COL_CALL VARCHAR(32),COL_TIME_ON DATETIME,COL_BAND VARCHAR(10),COL_MODE VARCHAR(10),COL_SUBMODE VARCHAR(10),COL_RST_SENT VARCHAR(10),COL_RST_RCVD VARCHAR(10),COL_GRIDSQUARE VARCHAR(8),COL_QSL_RCVD CHAR(1),COL_QSLRDATE DATETIME,COL_EQSL_QSL_RCVD CHAR(1),KEY station_time(station_id,COL_TIME_ON))');
    $s=$pdo->prepare("INSERT INTO TABLE_HRD_CONTACTS_V01 VALUES(?,?,?,?, '20m','SSB','USB','59','59','OL78','Y','2026-11-01','N')");
    for($i=1;$i<=63;$i++)$s->execute([$i,$i===63?2:1,$i===62?'TEST%_':($i%2===0?'BG5TEST':'JA1TEST'),'2026-10-'.str_pad((string)(1+$i%30),2,'0',STR_PAD_LEFT).' 12:00:00']);
    $pdo->exec('ALTER TABLE TABLE_HRD_CONTACTS_V01 ADD COL_FREQ BIGINT DEFAULT 14074391, ADD COL_FREQ_RX BIGINT NULL');
    $pdo->exec('CREATE TABLE qsl_images(qsoid INT,KEY(qsoid))');$pdo->exec('CREATE TABLE eQSL_images(qso_id INT,KEY(qso_id))');
    $bridge=['database'=>$db,'station_ids'=>[1]];
    $query=['page'=>1,'per_page'=>25];$pdo->prepared=0;
    $first=wavelog_database_query($pdo,$bridge,'qso',$query,'');
    perf_check((int)$first['data'][0]['frequency_hz']===14074391&&$first['data'][0]['frequency_rx_hz']===null,'Raw Hz fields retained');
    perf_check($pdo->prepared===2&&count($first['data'])===25&&$first['meta']['total']===62,'Two bounded page queries');
    $second=wavelog_database_query($pdo,$bridge,'qso',['page'=>2,'per_page'=>25],'');
    perf_check(!array_intersect(array_column($first['data'],'id'),array_column($second['data'],'id')),'Stable nonoverlapping pages');
    $filtered=wavelog_database_query($pdo,$bridge,'qso',$query,'bg5');perf_check($filtered['meta']['total']===30,'Substring case-insensitive SQL filtering');
    perf_check(wavelog_database_query($pdo,$bridge,'qso',$query,'%_')['meta']['total']===1,'Literal LIKE wildcards');
    perf_check(wavelog_database_query($pdo,$bridge,'qso',$query+['qso_since'=>'2026-10-01','qso_until'=>'2026-10-01'],'')['meta']['total']===2,'Inclusive date range');
    $pdo->exec("UPDATE TABLE_HRD_CONTACTS_V01 SET COL_TIME_ON='2026-10-01 12:00:59' WHERE COL_PRIMARY_KEY=30");
    $pdo->exec("UPDATE TABLE_HRD_CONTACTS_V01 SET COL_TIME_ON='2026-10-01 12:01:00' WHERE COL_PRIMARY_KEY=60");
    $minute=wavelog_database_query($pdo,$bridge,'qso',$query+['qso_since'=>'2026-10-01 12:00','qso_until'=>'2026-10-01 12:00'],'');
    perf_check($minute['meta']['total']===1&&$minute['data'][0]['id']===30,'End minute includes second 59 but excludes next minute');
    $pdo->exec("UPDATE TABLE_HRD_CONTACTS_V01 SET COL_TIME_ON='2026-10-01 23:59:59' WHERE COL_PRIMARY_KEY=30");
    $pdo->exec("UPDATE TABLE_HRD_CONTACTS_V01 SET COL_TIME_ON='2026-10-02 00:00:00' WHERE COL_PRIMARY_KEY=60");
    perf_check(wavelog_database_query($pdo,$bridge,'qso',$query+['qso_since'=>'2026-10-01T23:59','qso_until'=>'2026-10-01 23:59'],'')['meta']['total']===1,'Minute endpoint crosses midnight correctly');
    $pdo->exec("UPDATE TABLE_HRD_CONTACTS_V01 SET COL_TIME_ON='2026-10-01 12:00:00' WHERE COL_PRIMARY_KEY IN (30,60)");
    foreach([['2026-10-01 24:00','2026-10-02'],['2026-10-01 12:60','2026-10-02'],['2026-10-02','2026-10-01'],['2026-10-01 12:01','2026-10-01 12:00']] as [$since,$until]){
        try{wavelog_database_query($pdo,$bridge,'qso',$query+['qso_since'=>$since,'qso_until'=>$until],'');throw new LogicException('Invalid datetime accepted');}catch(InvalidArgumentException $expected){}
    }
    try{wavelog_database_query($pdo,$bridge,'qso',$query+['station_id'=>'2'],'');throw new LogicException('Station escape');}catch(InvalidArgumentException $expected){}
    try{wavelog_database_query($pdo,$bridge,'qso',$query+['qso_since'=>'2026-02-30'],'');throw new LogicException('Invalid date');}catch(InvalidArgumentException $expected){}
    $pdo->prepared=0;$flags=receipt_indicators($pdo,$bridge,array_column($first['data'],'id'));
    perf_check($pdo->prepared===1&&count($flags)===25,'Four indicators in one query');
    $pdo->exec('UPDATE TABLE_HRD_CONTACTS_V01 SET COL_QSL_RCVD="N" WHERE COL_PRIMARY_KEY=1');
    perf_check(wavelog_database_query($pdo,$bridge,'confirmation',$query,'')['meta']['total']===61,'Confirmation database filtering');
    $GLOBALS['fixtureConfig']=['db'=>array_replace($db,['database'=>$localName]),'wavelog'=>['base_url'=>'https://fixture.invalid/api/v2']];
    $scope=wavelog_database_scope($bridge);$GLOBALS['platform_tenant']=['id'=>str_repeat('a',32)];perf_check($scope!==wavelog_database_scope($bridge),'Cache owner scope');unset($GLOBALS['platform_tenant']);
    perf_check($scope!==wavelog_database_scope(array_replace($bridge,['station_ids'=>[2]])),'Cache station scope');
    perf_check($scope!==wavelog_database_scope(array_replace($bridge,['database'=>array_replace($db,['database'=>'other_fixture'])])),'Cache database scope');
    $pdo->exec('USE `'.$localName.'`');ensure_qsl_schema($pdo,dirname(__DIR__));
    $pdo->prepared=0;$source=wavelog_source();$rows=wavelog_store_page($pdo,$source,$first['data']);
    perf_check($pdo->prepared===2&&count($rows)===25,'Batch insert instead of per-row writes');
    $pdo->exec("UPDATE wavelog_qsos SET fetched_at='2020-01-01'");$pdo->prepared=0;
    wavelog_store_page($pdo,$source,$first['data']);perf_check($pdo->prepared===1,'Unchanged page performs no writes');
    perf_check((int)$pdo->query("SELECT COUNT(*) FROM wavelog_qsos WHERE fetched_at='2020-01-01'")->fetchColumn()===25,'Unchanged rows retain timestamps');
    $changed=$first['data'];$changed[0]['gridsquare']='PM95';wavelog_store_page($pdo,$source,$changed);
    perf_check((int)$pdo->query("SELECT COUNT(*) FROM wavelog_qsos WHERE fetched_at<>'2020-01-01'")->fetchColumn()===1,'Only changed row updated');
    echo "PASS: encrypted bounded local cache, tamper/expiry/owner/station isolation, database pagination/date/keyword filters, live indicators, batch upsert and no-op incremental reads. Local fixtures only.\n";
} finally {
    foreach([$name,$localName] as $database)$pdo->exec('DROP DATABASE IF EXISTS `'.$database.'`');
    if(is_dir($root)&&str_starts_with(realpath($root),realpath(sys_get_temp_dir()).DIRECTORY_SEPARATOR.'qsl_perf_')){foreach(new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root,FilesystemIterator::SKIP_DOTS),RecursiveIteratorIterator::CHILD_FIRST) as $item)$item->isDir()?rmdir($item->getPathname()):unlink($item->getPathname());rmdir($root);}
}
