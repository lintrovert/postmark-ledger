<?php
declare(strict_types=1);
require_once __DIR__.'/credential-vault.php';

function qsl_cache_path(string $group, string $key, ?string $root=null): ?string {
    if(!preg_match('/^[a-z-]{1,32}$/D',$group))throw new InvalidArgumentException('Invalid cache group');
    $root=$root??dirname(__DIR__,2);$dir=$root.'/backend/cache';
    if(is_link($dir))return null;
    if(!is_dir($dir)&&!@mkdir($dir,0700,true)&&!is_dir($dir))return null;
    return $dir.'/'.$group.'-'.hash('sha256',$key).'.cache';
}

function qsl_cache_read(string $group, string $key, ?string $root=null): ?array {
    try {
        $path=qsl_cache_path($group,$key,$root);
        if(!$path||is_link($path)||!is_file($path)||filesize($path)>8*1024*1024)return null;
        $raw=@file_get_contents($path);if(!is_string($raw))return null;
        $record=json_decode(vault_decrypt_bytes($raw,vault_runtime_key($root),'qsl-cache:v1:'.$group.':'.hash('sha256',$key)),true,64,JSON_THROW_ON_ERROR);
        if(!is_array($record)||($record['expires']??0)<time()||($record['created']??0)>time())return null;
        return $record;
    } catch(Throwable $error) {return null;}
}

function qsl_cache_write(string $group, string $key, array $data, int $ttl, ?string $root=null): void {
    $temp=null;
    try {
        if(!is_file(($root??dirname(__DIR__,2)).'/backend/tenant-config/.vault-runtime.php'))return;
        $path=qsl_cache_path($group,$key,$root);if(!$path||is_link($path))return;
        $ttl=max(1,min(600,$ttl));$now=time();
        $plain=json_encode(['created'=>$now,'expires'=>$now+$ttl,'data'=>$data],JSON_THROW_ON_ERROR);
        if(strlen($plain)>5*1024*1024)return;
        $cipher=vault_encrypt_bytes($plain,vault_runtime_key($root),'qsl-cache:v1:'.$group.':'.hash('sha256',$key));
        $temp=$path.'.'.bin2hex(random_bytes(8)).'.tmp';
        $handle=@fopen($temp,'xb');if(!$handle)return;
        @chmod($temp,0600);
        try {if(fwrite($handle,$cipher)!==strlen($cipher)||!fflush($handle))return;}finally{fclose($handle);}
        if(!@rename($temp,$path))return;
        $temp=null;
        $files=glob(dirname($path).'/*.cache')?:[];
        if(count($files)>256){
            usort($files,static fn($a,$b)=>(@filemtime($a)?:0)<=>(@filemtime($b)?:0));
            foreach(array_slice($files,0,count($files)-256) as $old)if(!is_link($old))@unlink($old);
        }
    } catch(Throwable $error) {
        error_log('QSL local cache unavailable; using live reads');
    } finally {if($temp!==null)@unlink($temp);}
}

function qsl_cache_database_key(array $database): string {
    $fields=['host','port','database','username','password','charset','ssl_ca'];$values=[];
    foreach($fields as $field)$values[$field]=$database[$field]??null;
    return hash('sha256',json_encode($values,JSON_THROW_ON_ERROR));
}

function qsl_schema_cached(PDO $pdo, string $root, array $database): void {
    if(PHP_SAPI==='cli'){ensure_qsl_schema($pdo,$root);return;}
    $version=hash('sha256',json_encode(qsl_schema_manifest(),JSON_THROW_ON_ERROR).hash_file('sha256',__DIR__.'/schema.php'));
    $key=qsl_cache_database_key($database).':'.$version;
    if(qsl_cache_read('schema',$key,$root)!==null)return;
    ensure_qsl_schema($pdo,$root);
    qsl_cache_write('schema',$key,['checked'=>true],300,$root);
}
