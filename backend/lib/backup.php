<?php
declare(strict_types=1);
require_once __DIR__.'/backup-archive.php';
require_once __DIR__.'/schema.php';
require_once __DIR__.'/key-integrity.php';
require_once __DIR__.'/credential-vault.php';
require_once __DIR__.'/secure-config.php';
require_once __DIR__.'/operations-lock.php';
require_once __DIR__.'/postmark-mode.php';

function backup_tables(): array {
    $tables=[];foreach(qsl_schema_manifest() as $group)foreach(array_keys($group) as $table)$tables[]=$table;
    return $tables;
}

function backup_schema_id(string $root,array $omit=[]): string {
    $hash=hash_init('sha256');
    foreach(array_keys(qsl_schema_manifest()) as $file){
        if (in_array($file,$omit,true)) continue;
        $sql=@file_get_contents($root.'/database/'.$file);
        if(!is_string($sql))throw new RuntimeException('BACKUP_SCHEMA_FILES_MISSING');
        hash_update($hash,$file."\0".str_replace("\r\n","\n",$sql));
    }
    return hash_final($hash);
}

function backup_identifier(string $value): string {
    if(!preg_match('/^[A-Za-z0-9_]{1,64}$/D',$value)||in_array(strtolower($value),['mysql','sys','information_schema','performance_schema'],true))throw new RuntimeException('BACKUP_IDENTIFIER_INVALID');
    return '`'.$value.'`';
}

function backup_connection(array $db): PDO {
    if(!postmark_database_allowed($db['host']??''))throw new RuntimeException('BACKUP_LOCAL_DATABASE_REQUIRED');
    $options=[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC,PDO::ATTR_EMULATE_PREPARES=>false,PDO::ATTR_STRINGIFY_FETCHES=>true];
    if(!empty($db['ssl_ca'])){$options[PDO::MYSQL_ATTR_SSL_CA]=$db['ssl_ca'];$options[PDO::MYSQL_ATTR_SSL_VERIFY_SERVER_CERT]=true;}
    $pdo=new MemberPDO(sprintf('mysql:host=%s;port=%d;charset=utf8mb4',$db['host'],(int)($db['port']??3306)),$db['username'],$db['password'],$options);
    $pdo->exec("SET time_zone='+00:00'");return $pdo;
}

function backup_select_storage(MemberPDO $pdo,string $root,string $storage): void {
    $database = member_table_prefix($storage) === '' ? $storage : $root;
    $pdo->scope('');
    $pdo->exec('USE '.backup_identifier($database));
    $pdo->scope($storage);
}

function backup_file_allowed(string $file): bool {
    if($file==='backend/tenant-config/example-db.php')return false;
    if(in_array($file,['backend/config.php','backend/install.lock','frontend/config.js','backend/tenant-config/.vault-runtime.php','backend/tenant-config/.invite-key.php','backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh'],true))return true;
    return (bool)preg_match('~^backend/tenant-config/[A-Za-z0-9][A-Za-z0-9_-]{0,127}\.php$~D',$file);
}

function backup_files(string $root): array {
    $files=['backend/config.php','backend/install.lock','frontend/config.js','backend/tenant-config/.vault-runtime.php','backend/tenant-config/.invite-key.php','backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh'];
    foreach(glob($root.'/backend/tenant-config/*.php') as $path){$file='backend/tenant-config/'.basename($path);if(backup_file_allowed($file))$files[]=$file;}
    $result=[];
    foreach(array_unique($files) as $file){
        $path=$root.'/'.$file;
        if(is_link($path))throw new RuntimeException('BACKUP_CONFIG_SYMLINK_UNSUPPORTED');
        if(!is_file($path))continue;
        $resolved=realpath($path);
        if(!$resolved||!backup_inside($resolved,$root)||filesize($path)>4194304)throw new RuntimeException('BACKUP_CONFIG_FILE_INVALID');
        $bytes=@file_get_contents($path);if(!is_string($bytes))throw new RuntimeException('BACKUP_CONFIG_READ_FAILED');
        $result[$file]=$bytes;
    }
    foreach(['backend/config.php','backend/install.lock','frontend/config.js','backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh'] as $required)if(!isset($result[$required]))throw new RuntimeException('BACKUP_INSTALLATION_INCOMPLETE');
    return $result;
}

function backup_columns(PDO $pdo, string $table): array {
    $columns=[];
    foreach($pdo->query('SHOW FULL COLUMNS FROM '.backup_identifier($table)) as $row)$columns[]=['name'=>$row['Field'],'type'=>$row['Type'],'null'=>$row['Null'],'extra'=>$row['Extra'],'collation'=>$row['Collation']];
    return $columns;
}

function backup_columns_match(array $left, array $right): bool {
    $byName=static function(array $columns): array {$result=[];foreach($columns as $column)$result[$column['name']]=$column;ksort($result);return $result;};
    return $byName($left)===$byName($right);
}

function backup_directory_snapshots(string $root,string $temp): array {
    $snapshots=[];
    foreach (['spb-offices.sqlite','demo-offices-synthetic.sqlite'] as $name) {
        $source=$root.'/backend/data/'.$name;
        if (is_link($source)) throw new RuntimeException('BACKUP_DIRECTORY_SYMLINK');
        if (!is_file($source)) continue;
        $db=new PDO('sqlite:'.$source,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
        $path=$temp.'/'.$name;
        $db->exec('PRAGMA busy_timeout=10000');
        $db->exec('VACUUM INTO '.$db->quote($path));
        $snapshots[$name]=['size'=>filesize($path),'sha256'=>hash_file('sha256',$path)];
    }
    return $snapshots;
}

function backup_create(string $root, string $output, #[SensitiveParameter] string $password): array {
    $root=realpath($root)?:throw new RuntimeException('BACKUP_ROOT_INVALID');qsl_key_integrity($root);
    $output=backup_new_path($output,$root);backup_require_crypto();
    $lease=new QslOperationsLock($root,true);$files=backup_files($root);$config=require $root.'/backend/config.php';
    $pdo=backup_connection($config['db']);$rootDb=$config['db']['database'];backup_identifier($rootDb);
    $writer=null;
    $pending=$output.'.'.bin2hex(random_bytes(12)).'.partial';
    $temp=sys_get_temp_dir().'/postmark-snapshot-'.bin2hex(random_bytes(16));
    if (!mkdir($temp,0700)) throw new RuntimeException('BACKUP_SNAPSHOT_FAILED');
    try {
        $pdo->exec('USE '.backup_identifier($rootDb));
        if(qsl_schema_pending($pdo))throw new RuntimeException('BACKUP_SCHEMA_UPGRADE_REQUIRED');
        $pdo->exec('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ');$pdo->exec('START TRANSACTION WITH CONSISTENT SNAPSHOT');
        $databases=[$rootDb];
        foreach($pdo->query('SELECT id,status,database_name FROM qsl_platform_users') as $user){
            if(!preg_match('/^[a-f0-9]{32}$/D',$user['id'])||$user['status']==='provisioning')throw new RuntimeException('BACKUP_ACCOUNT_PROVISIONING_OR_INVALID');
            if($user['database_name']===null){if(!in_array($user['status'],['pending','deleted','banned','disabled'],true))throw new RuntimeException('BACKUP_ACCOUNT_DATABASE_MISSING');continue;}
            if(!member_storage_matches($user['id'],$user['database_name']))throw new RuntimeException('BACKUP_ACCOUNT_DATABASE_INVALID');
            $databases[]=$user['database_name'];
        }
        if(count($databases)!==count(array_unique($databases)))throw new RuntimeException('BACKUP_DATABASE_DUPLICATE');
        $tables=backup_tables();$metadata=[];$memberTables=[];
        foreach($databases as $storage){
            $prefix=member_table_prefix($storage);
            if($prefix!=='')foreach($tables as $name)$memberTables[$prefix.$name]=true;
        }
        foreach($databases as $database){
            backup_select_storage($pdo,$rootDb,$database);
            if(qsl_schema_pending($pdo))throw new RuntimeException('BACKUP_SCHEMA_UPGRADE_REQUIRED');
            $s=$pdo->prepare('SELECT TABLE_NAME,ENGINE,TABLE_TYPE,AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=?');$prefix=member_table_prefix($database);
            $s->execute([$prefix===''?$database:$rootDb]);$status=[];
            foreach($s as $row){
                if($database===$rootDb&&isset($memberTables[$row['TABLE_NAME']]))continue;
                if($prefix!==''&&!str_starts_with($row['TABLE_NAME'],$prefix))continue;
                $row['TABLE_NAME']=substr($row['TABLE_NAME'],strlen($prefix));$status[]=$row;
            }
            if(count($status)!==count($tables)||array_diff(array_column($status,'TABLE_NAME'),$tables))throw new RuntimeException('BACKUP_CUSTOM_TABLES_UNSUPPORTED');
            foreach($status as $table){
                if($table['ENGINE']!=='InnoDB'||$table['TABLE_TYPE']!=='BASE TABLE')throw new RuntimeException('BACKUP_NON_TRANSACTIONAL_TABLE');
                $metadata[$database][$table['TABLE_NAME']]=['columns'=>backup_columns($pdo,$table['TABLE_NAME']),'auto_increment'=>$table['AUTO_INCREMENT']];
            }
            if((int)$pdo->query('SELECT COUNT(*) FROM qsl_platform_invites WHERE code_cipher IS NOT NULL')->fetchColumn()>0&&!isset($files['backend/tenant-config/.invite-key.php']))throw new RuntimeException('BACKUP_INVITE_KEY_MISSING');
        }
        $writer=new QslBackupWriter($pending,$password);
        $manifest=['type'=>'manifest','format'=>1,'created_at'=>gmdate('c'),'schema'=>backup_schema_id($root),'root_database'=>$rootDb,'databases'=>$databases,'files'=>array_keys($files),'tables'=>$tables];
        $manifest['directories']=backup_directory_snapshots($root,$temp);
        $writer->record($manifest);
        foreach($files as $path=>$bytes)$writer->record(['type'=>'file','path'=>$path,'sha256'=>hash('sha256',$bytes),'data'=>base64_encode($bytes)]);
        foreach ($manifest['directories'] as $name=>$meta) {
            $handle=fopen($temp.'/'.$name,'rb');
            try {
                for ($offset=0;$offset<$meta['size'];$offset+=strlen($chunk)) {
                    $chunk=fread($handle,1048576);
                    if ($chunk===false || $chunk==='') throw new RuntimeException('BACKUP_DIRECTORY_READ');
                    $writer->record(['type'=>'directory_chunk','name'=>$name,'offset'=>$offset,'data'=>base64_encode($chunk)]);
                }
            } finally {fclose($handle);}
        }
        $rows=0;
        foreach($databases as $database){
            backup_select_storage($pdo,$rootDb,$database);
            foreach($tables as $table){
                $writer->record(['type'=>'table','database'=>$database,'table'=>$table]+$metadata[$database][$table]);$count=0;
                $pdo->setAttribute(PDO::MYSQL_ATTR_USE_BUFFERED_QUERY,false);
                $statement=$pdo->query('SELECT * FROM '.backup_identifier($table));
                while($row=$statement->fetch(PDO::FETCH_NUM)){$writer->record(['type'=>'row','values'=>array_map(static fn($v)=>$v===null?null:base64_encode((string)$v),$row)]);$count++;}
                $statement->closeCursor();$pdo->setAttribute(PDO::MYSQL_ATTR_USE_BUFFERED_QUERY,true);$rows+=$count;
                $writer->record(['type'=>'table_end','rows'=>$count]);
            }
        }
        foreach($files as $path=>$bytes)if(@file_get_contents($root.'/'.$path)!==$bytes)throw new RuntimeException('BACKUP_CONFIG_CHANGED');
        $writer->record(['type'=>'end','rows'=>$rows,'tables'=>count($databases)*count($tables)],true);unset($writer);$pdo->commit();
        $report=backup_verify($pending,$password,$root);
        if(!@link($pending,$output))throw new RuntimeException(file_exists($output)?'BACKUP_DESTINATION_EXISTS':'BACKUP_PUBLISH_FAILED');
        return ['databases'=>count($databases),'tables'=>$report['tables'],'rows'=>$report['rows'],'files'=>count($files),'archive'=>$output];
    } catch(Throwable $error){
        if($pdo->inTransaction())$pdo->rollBack();unset($writer);throw $error;
    } finally {if (is_file($pending)) unlink($pending);foreach (glob($temp.'/*.sqlite')?:[] as $f) unlink($f);rmdir($temp);}
}

function backup_key_bytes(string $php): string {
    $tokens=array_values(array_filter(token_get_all($php),static fn($token)=>!is_array($token)||!in_array($token[0],[T_WHITESPACE],true)));
    if(count($tokens)!==4||!is_array($tokens[0])||$tokens[0][0]!==T_OPEN_TAG||!is_array($tokens[1])||$tokens[1][0]!==T_RETURN||!is_array($tokens[2])||$tokens[2][0]!==T_CONSTANT_ENCAPSED_STRING||$tokens[3]!==';')throw new RuntimeException('BACKUP_KEY_FILE_INVALID');
    $literal=$tokens[2][1];$raw=base64_decode(substr($literal,1,-1),true);
    if(!is_string($raw)||strlen($raw)!==32)throw new RuntimeException('BACKUP_KEY_FILE_INVALID');return $raw;
}

// Inspect the generated wrapper without executing PHP from an archive.
function backup_config_envelope(string $php,string $path): string {
    $tokens=static fn(string $code)=>array_values(array_filter(token_get_all(str_replace("\r\n","\n",$code)),static fn($t)=>!is_array($t)||$t[0]!==T_WHITESPACE));
    $actual=$tokens($php);$strings=[];
    foreach($actual as $t)if(is_array($t)&&$t[0]===T_CONSTANT_ENCAPSED_STRING){
        if($t[1][0]!=="'")throw new RuntimeException('BACKUP_CONFIG_FORMAT_INVALID');
        $strings[]=preg_replace_callback("/\\\\([\\\\'])/",static fn($m)=>$m[1],substr($t[1],1,-1));
    }
    if(count($strings)!==4||$strings[2]!=='config:'.$path)throw new RuntimeException('BACKUP_CONFIG_FORMAT_INVALID');
    $expected=$tokens(migration_config_wrapper($strings[2],$strings[3],$path==='backend/config.php'));
    $normalize=static fn($t)=>is_array($t)?[$t[0],$t[1]]:$t;
    if(array_map($normalize,$actual)!==array_map($normalize,$expected))throw new RuntimeException('BACKUP_CONFIG_FORMAT_INVALID');
    return $strings[3];
}

function backup_verify_configs(array $configs,?string $runtime,string $root): void {
    if($runtime===null)throw new RuntimeException('BACKUP_RUNTIME_KEY_MISSING');
    $kid=vault_key_id($root);
    foreach($configs as $path=>$envelope){
        $e=json_decode($envelope,true,32,JSON_THROW_ON_ERROR);$owner='config:'.$path;
        if(($e['v']??null)!==1||($e['owner']??null)!==$owner||($e['kid']??null)!==$kid)throw new RuntimeException('VAULT_IDENTITY_MISMATCH');
        $aad='qsl-vault:v1:'.$owner.':'.$kid;
        $dek=vault_decrypt_bytes($e['runtime'],$runtime,$aad.':runtime');
        try{$config=json_decode(vault_decrypt_bytes($e['payload'],$dek,$aad),true,32,JSON_THROW_ON_ERROR);}
        finally{sodium_memzero($dek);}
        if(!is_array($config))throw new RuntimeException('BACKUP_CONFIG_FORMAT_INVALID');
        if(isset($config['db'])&&!postmark_database_allowed($config['db']['host']??''))throw new RuntimeException('BACKUP_LOCAL_DATABASE_REQUIRED');
    }
}

function backup_verify(string $input, #[SensitiveParameter] string $password, string $root, ?callable $consume=null): array {
    $manifest=null;$fileIndex=0;$tableIndex=0;$table=null;$count=0;$rows=0;$finished=false;$runtime=null;$inviteKey=null;$configs=[];
    foreach(backup_records($input,$password) as $record){
        $type=$record['type']??'';
        if($manifest===null){
            $tables=backup_tables();
            $omit=[];
            foreach (['atlas-review-notes.sql','atlas.sql','workdesk.sql'] as $addition) {
                if (($record['schema']??'')===backup_schema_id($root,$omit)) break;
                $omit[]=$addition;
                $tables=array_values(array_diff($tables,array_keys(qsl_schema_manifest()[$addition])));
            }
            if($type!=='manifest'||($record['format']??null)!==1||($record['schema']??'')!==backup_schema_id($root,$omit)||($record['tables']??[])!==$tables)throw new RuntimeException('BACKUP_SCHEMA_VERSION_MISMATCH');
            $dbs=$record['databases']??null;$paths=$record['files']??null;
            if(!is_array($dbs)||!array_is_list($dbs)||count($dbs)<1||count($dbs)>10000||count(array_unique($dbs))!==count($dbs)||$dbs[0]!==($record['root_database']??null)||!is_array($paths)||!array_is_list($paths)||count($paths)>20000||count(array_unique($paths))!==count($paths))throw new RuntimeException('BACKUP_MANIFEST_INVALID');
            foreach($dbs as $i=>$db){if(!is_string($db))throw new RuntimeException('BACKUP_MANIFEST_INVALID');backup_identifier($db);if($i>0&&!preg_match('/^(?:postmark_u_|member_)[a-f0-9]{32}$/D',$db))throw new RuntimeException('BACKUP_MANIFEST_INVALID');}
            foreach($paths as $path)if(!is_string($path)||!backup_file_allowed($path))throw new RuntimeException('BACKUP_FILE_PATH_INVALID');
            foreach(['backend/config.php','backend/install.lock','frontend/config.js','backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh'] as $path)if(!in_array($path,$paths,true))throw new RuntimeException('BACKUP_REQUIRED_FILE_MISSING');
            $directories=$record['directories']??[];
            if (!is_array($directories) || array_diff(array_keys($directories),['spb-offices.sqlite','demo-offices-synthetic.sqlite'])) throw new RuntimeException('BACKUP_DIRECTORY_INVALID');
            foreach ($directories as $meta) if(!is_array($meta)||!is_int($meta['size']??null)||$meta['size']<=0||!is_string($meta['sha256']??null)||!preg_match('/^[a-f0-9]{64}$/D',$meta['sha256'])) throw new RuntimeException('BACKUP_DIRECTORY_INVALID');
            $offset=0;$digest=hash_init('sha256');
            $manifest=$record;
        }elseif($fileIndex<count($manifest['files'])){
            if($type!=='file'||($record['path']??'')!==$manifest['files'][$fileIndex]||!is_string($record['data']??null))throw new RuntimeException('BACKUP_FILE_ORDER_INVALID');
            $bytes=base64_decode($record['data'],true);
            if($bytes===false||strlen($bytes)>4194304||hash('sha256',$bytes)!==($record['sha256']??''))throw new RuntimeException('BACKUP_FILE_INTEGRITY_FAILED');
            if(in_array($record['path'],['backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh'],true)&&str_replace("\r\n","\n",trim($bytes))!==str_replace("\r\n","\n",trim(file_get_contents($root.'/'.$record['path']))))throw new RuntimeException('BACKUP_PUBLIC_KEY_MISMATCH');
            if($record['path']==='backend/tenant-config/.vault-runtime.php')$runtime=backup_key_bytes($bytes);
            if($record['path']==='backend/tenant-config/.invite-key.php')$inviteKey=backup_key_bytes($bytes);
            if($record['path']==='backend/config.php'||preg_match('~^backend/tenant-config/[A-Za-z0-9][A-Za-z0-9_-]*\.php$~D',$record['path']))$configs[$record['path']]=backup_config_envelope($bytes,$record['path']);
            $fileIndex++;
            if($fileIndex===count($manifest['files']))backup_verify_configs($configs,$runtime,$root);
        }elseif ($directories) {
            $name=array_key_first($directories);
            if ($type!=='directory_chunk'||($record['name']??null)!==$name||($record['offset']??null)!==$offset) throw new RuntimeException('BACKUP_DIRECTORY_ORDER');
            $chunk=base64_decode($record['data']??'',true);
            if ($chunk===false || strlen($chunk)!==min(1048576,$directories[$name]['size']-$offset)) throw new RuntimeException('BACKUP_DIRECTORY_SIZE');
            $offset+=strlen($chunk);hash_update($digest,$chunk);
            if ($offset===$directories[$name]['size']) {
                if (!hash_equals($directories[$name]['sha256'],hash_final($digest))) throw new RuntimeException('BACKUP_DIRECTORY_HASH');
                unset($directories[$name]);$offset=0;$digest=hash_init('sha256');
            }
        }elseif($type==='table'&&$table===null){
            $expectedDb=$manifest['databases'][intdiv($tableIndex,count($manifest['tables']))]??null;$expectedTable=$manifest['tables'][$tableIndex%count($manifest['tables'])];
            if(($record['database']??null)!==$expectedDb||($record['table']??null)!==$expectedTable||!is_array($record['columns']??null)||!array_is_list($record['columns'])||!count($record['columns'])||count($record['columns'])>256)throw new RuntimeException('BACKUP_TABLE_ORDER_INVALID');
            $names=[];foreach($record['columns'] as $column){if(!is_array($column)||!is_string($column['name']??null))throw new RuntimeException('BACKUP_COLUMNS_INVALID');backup_identifier($column['name']);$names[]=$column['name'];}
            if(count(array_unique($names))!==count($names))throw new RuntimeException('BACKUP_COLUMNS_INVALID');
            if(($record['auto_increment']??null)!==null&&(!is_string($record['auto_increment'])||!preg_match('/^[1-9][0-9]{0,19}$/D',$record['auto_increment'])))throw new RuntimeException('BACKUP_SEQUENCE_INVALID');
            $table=$record;$count=0;
        }elseif($type==='row'&&$table!==null){
            if(!is_array($record['values']??null)||!array_is_list($record['values'])||count($record['values'])!==count($table['columns']))throw new RuntimeException('BACKUP_ROW_INVALID');
            $decoded=[];foreach($record['values'] as $v){if($v!==null&&(!is_string($v)||base64_decode($v,true)===false))throw new RuntimeException('BACKUP_ROW_INVALID');$decoded[]=$v===null?null:base64_decode($v,true);}
            $row=array_combine(array_column($table['columns'],'name'),$decoded);
            if($table['table']==='qsl_platform_invites'&&($row['code_cipher']??null)!==null){
                $raw=base64_decode($row['code_cipher'],true);
                if($inviteKey===null||$raw===false||strlen($raw)<29||openssl_decrypt(substr($raw,28),'aes-256-gcm',$inviteKey,OPENSSL_RAW_DATA,substr($raw,0,12),substr($raw,12,16),'qsl-invitation')===false)throw new RuntimeException('BACKUP_INVITE_CIPHER_INVALID');
            }
            if($table['database']===$manifest['root_database']&&$table['table']==='qsl_platform_users'&&($row['database_name']??null)!==null){
                if(!member_storage_matches($row['id']??'',$row['database_name'])||!in_array($row['database_name'],$manifest['databases'],true))throw new RuntimeException('BACKUP_ACCOUNT_DATABASE_INVALID');
            }
            $count++;$rows++;
        }elseif($type==='table_end'&&$table!==null){
            if(($record['rows']??null)!==$count)throw new RuntimeException('BACKUP_ROW_COUNT_MISMATCH');$table=null;$tableIndex++;
        }elseif($type==='end'&&$table===null){
            if($tableIndex!==count($manifest['databases'])*count($manifest['tables'])||($record['tables']??null)!==$tableIndex||($record['rows']??null)!==$rows)throw new RuntimeException('BACKUP_TOTAL_MISMATCH');$finished=true;
        }else throw new RuntimeException('BACKUP_RECORD_ORDER_INVALID');
        if($consume)$consume($record);
    }
    if(!$finished)throw new RuntimeException('BACKUP_INCOMPLETE');
    return ['manifest'=>$manifest,'rows'=>$rows,'tables'=>$tableIndex];
}

function backup_restore(string $root, string $input, #[SensitiveParameter] string $password, array $target, string $directory): array {
    qsl_key_integrity($root);$directory=backup_new_path($directory,$root);
    $lease=new QslOperationsLock($root,true);
    $fingerprint=hash_file('sha256',$input);$verified=backup_verify($input,$password,$root);$manifest=$verified['manifest'];
    if(!hash_equals($fingerprint,hash_file('sha256',$input)))throw new RuntimeException('RESTORE_ARCHIVE_CHANGED');
    $pdo=backup_connection($target);$created=[];$files=[];$directories=[];$current=null;$statement=null;$sequences=[];
    $lockName='qsl-restore-'.substr(hash('sha256',$manifest['root_database']),0,48);
    $s=$pdo->prepare('SELECT GET_LOCK(?,0)');$s->execute([$lockName]);if((int)$s->fetchColumn()!==1)throw new RuntimeException('RESTORE_BUSY');
    try {
        foreach($manifest['databases'] as $database){if(member_table_prefix($database)!=='')continue;$s=$pdo->prepare('SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?');$s->execute([$database]);if($s->fetchColumn()!==false)throw new RuntimeException('RESTORE_DATABASE_EXISTS');}
        if(!mkdir($directory,0700))throw new RuntimeException('RESTORE_DIRECTORY_CREATE_FAILED');$directories[]=$directory;
        foreach(['backend','frontend','backend/tenant-config','backend/data'] as $relative){$path=$directory.'/'.$relative;if(!mkdir($path,0700))throw new RuntimeException('RESTORE_DIRECTORY_CREATE_FAILED');$directories[]=$path;}
        foreach($manifest['databases'] as $database){
            if(member_table_prefix($database)===''){$pdo->exec('CREATE DATABASE '.backup_identifier($database).' CHARACTER SET utf8mb4');$created[]=$database;}
            backup_select_storage($pdo,$manifest['root_database'],$database);ensure_qsl_schema($pdo,$root);
            // This fresh schema is populated from the archive, including its settings singleton.
            $pdo->exec('DELETE FROM postmark_tracking_settings WHERE id=1');
        }
        $pdo->beginTransaction();
        backup_verify($input,$password,$root,function(array $record) use($pdo,$directory,$manifest,&$files,&$current,&$statement,&$sequences){
            if($record['type']==='manifest'){
                if($record!==$manifest)throw new RuntimeException('RESTORE_ARCHIVE_CHANGED');
            }elseif($record['type']==='file'){
                $path=$directory.'/'.$record['path'];$handle=@fopen($path,'xb');if(!$handle)throw new RuntimeException('RESTORE_FILE_CREATE_FAILED');$files[]=$path;
                try{@chmod($path,0600);backup_write_bytes($handle,base64_decode($record['data'],true));if(!fflush($handle))throw new RuntimeException('RESTORE_FILE_WRITE_FAILED');}finally{fclose($handle);}
            }elseif ($record['type']==='directory_chunk') {
                $path=$directory.'/backend/data/'.$record['name'];
                $first=$record['offset']===0;
                $handle=fopen($path,$first?'xb':'ab');
                if (!$handle) throw new RuntimeException('RESTORE_FILE_CREATE_FAILED');
                if ($first) {$files[]=$path;chmod($path,0600);}
                try { backup_write_bytes($handle,base64_decode($record['data'],true));if(!fflush($handle))throw new RuntimeException('RESTORE_FILE_WRITE_FAILED'); }
                finally {fclose($handle);}
            }elseif($record['type']==='table'){
                backup_select_storage($pdo,$manifest['root_database'],$record['database']);$current=$record;
                if($record['auto_increment']!==null)$sequences[]=[$record['database'],$record['table'],$record['auto_increment']];
                if(!backup_columns_match(backup_columns($pdo,$record['table']),$record['columns']))throw new RuntimeException('RESTORE_COLUMNS_MISMATCH');
                $names=array_column($record['columns'],'name');
                $statement=$pdo->prepare('INSERT INTO '.backup_identifier($record['table']).' ('.implode(',',array_map('backup_identifier',$names)).') VALUES ('.implode(',',array_fill(0,count($names),'?')).')');
            }elseif($record['type']==='row'){
                $values=array_map(static fn($v)=>$v===null?null:base64_decode($v,true),$record['values']);
                foreach($values as $i=>$value)$statement->bindValue($i+1,$value,$value===null?PDO::PARAM_NULL:PDO::PARAM_STR);
                $statement->execute();
            }elseif($record['type']==='table_end'){
                $count=(int)$pdo->query('SELECT COUNT(*) FROM '.backup_identifier($current['table']))->fetchColumn();
                if($count!==$record['rows'])throw new RuntimeException('RESTORE_ROW_COUNT_MISMATCH');
            }
        });
        if(!hash_equals($fingerprint,hash_file('sha256',$input)))throw new RuntimeException('RESTORE_ARCHIVE_CHANGED');
        foreach($manifest['databases'] as $database){
            backup_select_storage($pdo,$manifest['root_database'],$database);$pdo->exec('DELETE FROM admin_sessions');
            $pdo->exec('UPDATE admin_email_verifications SET challenge_hash=NULL,challenge_email_hash=NULL,challenge_auth_version=NULL,expires_at=0,failures=0');
            $pdo->exec('UPDATE qsl_password_resets SET token_hash=NULL,expires_at=0,failures=0');
            $pdo->exec('DELETE FROM qsl_recovery_mail');
        }
        $pdo->commit();
        foreach($sequences as [$database,$table,$next]){backup_select_storage($pdo,$manifest['root_database'],$database);$pdo->exec('ALTER TABLE '.backup_identifier($table).' AUTO_INCREMENT='.$next);}
        qsl_key_integrity($directory);
        foreach(['backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh','backend/tenant-config/.vault-runtime.php'] as $file)if(is_file($directory.'/'.$file))@chmod($directory.'/'.$file,0400);
        return ['databases'=>count($manifest['databases']),'physical_databases'=>count($created),'tables'=>$verified['tables'],'rows'=>$verified['rows'],'files'=>count($files),'directory'=>$directory,'sessions'=>'cleared'];
    } catch(Throwable $error){
        if($pdo->inTransaction())$pdo->rollBack();
        $clean=true;
        foreach(array_reverse($created) as $database){try{$pdo->exec('DROP DATABASE '.backup_identifier($database));}catch(Throwable $cleanup){$clean=false;}}
        foreach(array_reverse($files) as $path)if(is_file($path)&&!is_link($path)){@chmod($path,0600);if(!@unlink($path))$clean=false;}
        foreach(array_reverse($directories) as $path)if(is_dir($path)&&!is_link($path)&&!@rmdir($path))$clean=false;
        if(!$clean)throw new RuntimeException('RESTORE_FAILED_CLEANUP_REQUIRED',0,$error);
        throw $error;
    } finally {$s=$pdo->prepare('SELECT RELEASE_LOCK(?)');$s->execute([$lockName]);}
}
