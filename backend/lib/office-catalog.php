<?php
declare(strict_types=1);
require_once __DIR__.'/spb-search.php';

const SPB_DATABASE = __DIR__.'/../data/spb-offices.sqlite';

function spb_schema(PDO $db): void {
    $db->exec("CREATE TABLE IF NOT EXISTS offices(id TEXT PRIMARY KEY,name TEXT NOT NULL,region TEXT NOT NULL,address TEXT NOT NULL,postal_code TEXT NOT NULL);
        CREATE TABLE IF NOT EXISTS edits(id TEXT PRIMARY KEY,name TEXT,address TEXT,postal_code TEXT);
        CREATE TABLE IF NOT EXISTS office_meta(id TEXT PRIMARY KEY,updated INTEGER DEFAULT 0,revision INTEGER DEFAULT 0,source_path TEXT DEFAULT '');
        CREATE INDEX IF NOT EXISTS office_region ON offices(region);
        CREATE VIEW IF NOT EXISTS catalog AS SELECT o.id,COALESCE(e.name,o.name) AS name,o.region,
            COALESCE(e.address,o.address) AS address,COALESCE(e.postal_code,o.postal_code) AS postal_code,
            COALESCE(m.revision,0) AS revision,(e.id IS NOT NULL) AS edited,'' AS source_path
            FROM offices o LEFT JOIN edits e ON e.id=o.id LEFT JOIN office_meta m ON m.id=o.id");
    if (!$db->query("SELECT 1 FROM sqlite_master WHERE name='office_fts'")->fetchColumn()) spb_create_search_index($db);
    $db->exec('PRAGMA user_version=11');
}

function spb_install_directory(string $target=SPB_DATABASE): void {
    if (is_file($target)) return;
    $seed=__DIR__.'/../../database/postal-offices.ndjson.gz';
    if (!is_file($seed)) throw new RuntimeException('找不到随项目提供的邮局名录。');
    $lock=fopen($target.'.init.lock','c');
    if (!$lock) throw new RuntimeException('名录目录不可写。');
    $tmp=null;
    try {
        if (!flock($lock,LOCK_EX)) throw new RuntimeException('无法初始化名录。');
        clearstatcache(true,$target);
        if (is_file($target)) return;
        $tmp=tempnam(dirname($target),'office-seed-');
        if ($tmp===false) throw new RuntimeException('无法创建名录文件。');
        $db=new PDO('sqlite:'.$tmp,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
        $db->beginTransaction();
        $db->exec('CREATE TABLE offices(id TEXT PRIMARY KEY,name TEXT NOT NULL,region TEXT NOT NULL,address TEXT NOT NULL,postal_code TEXT NOT NULL)');
        $insert=$db->prepare('INSERT INTO offices VALUES(?,?,?,?,?)');
        $stream=gzopen($seed,'rb');
        if (!$stream) throw new RuntimeException('无法打开邮局名录。');
        try {
            $count=0;
            while (($line=gzgets($stream))!==false) {
                [$province,$city,$district,$name,$address,$postal]=json_decode($line,true,16,JSON_THROW_ON_ERROR);
                $parts=array_unique(array_filter([$province,$city,$district],'strlen'));
                $region=implode('',$parts);
                foreach ($parts as $part) if (str_starts_with($address,$part)) $address=ltrim(substr($address,strlen($part)));
                $full=$region.$address;
                $id='xls-'.hash('sha256',json_encode([$region,$name,$full],JSON_THROW_ON_ERROR));
                $insert->execute([$id,$name,$region,$full,$postal]);
                $count++;
            }
            if ($count!==54653) throw new RuntimeException('名录数据不完整。');
        } finally { gzclose($stream); }
        spb_schema($db);
        $db->commit();
        unset($insert,$db);
        if (!rename($tmp,$target)) throw new RuntimeException('无法保存邮局名录。');
        $tmp=null;
    } finally {
        unset($insert,$db);
        if (is_string($tmp) && is_file($tmp)) unlink($tmp);
        fclose($lock);
    }
}

function spb_edit_office(PDO $db,array $input): void {
    $action=$input['action']??'';
    $id=$input['id']??null;
    if (!in_array($action,['edit','restore'],true) || !is_string($id) || !is_int($input['revision']??null)) throw new InvalidArgumentException('网点或操作无效。');
    $db->exec('PRAGMA busy_timeout=5000');
    $db->exec('BEGIN IMMEDIATE');
    try {
        $query=$db->prepare('SELECT revision FROM catalog WHERE id=?');
        $query->execute([$id]);
        $version=$query->fetchColumn();
        if ($version===false) throw new InvalidArgumentException('未找到网点。');
        if ((int)$version!==$input['revision']) throw new DomainException('网点已被修改，请重新查询。');
        if ($action==='restore') {
            $db->prepare('DELETE FROM edits WHERE id=?')->execute([$id]);
        } else {
            foreach (['name'=>160,'address'=>2000,'postal_code'=>6] as $key=>$limit) {
                if (!is_string($input[$key]??null) || mb_strlen($input[$key])>$limit) throw new InvalidArgumentException('请检查网点资料。');
            }
            if (trim($input['name'])==='' || trim($input['address'])==='' || ($input['postal_code']!=='' && !preg_match('/^\d{6}$/D',$input['postal_code']))) throw new InvalidArgumentException('请填写网点名称、地址和有效的六位邮编。');
            $db->prepare('INSERT OR REPLACE INTO edits VALUES(?,?,?,?)')->execute([$id,trim($input['name']),trim($input['address']),$input['postal_code']]);
        }
        $db->prepare('INSERT INTO office_meta(id,revision) VALUES(?,1) ON CONFLICT(id) DO UPDATE SET revision=revision+1')->execute([$id]);
        $db->exec('COMMIT');
    } catch (Throwable $e) { $db->exec('ROLLBACK'); throw $e; }
}
