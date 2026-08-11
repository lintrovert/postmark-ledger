<?php
declare(strict_types=1);

function backup_require_crypto(): void {
    if(!extension_loaded('sodium'))throw new RuntimeException('BACKUP_SODIUM_REQUIRED');
}

function backup_write_bytes($file, string $bytes): void {
    $offset=0;$size=strlen($bytes);
    while($offset<$size){$n=fwrite($file,substr($bytes,$offset));if(!$n)throw new RuntimeException('BACKUP_WRITE_FAILED');$offset+=$n;}
}

function backup_read_bytes($file, int $size): string {
    $bytes='';
    while(strlen($bytes)<$size){$part=fread($file,$size-strlen($bytes));if($part===false||$part==='')throw new RuntimeException('BACKUP_TRUNCATED');$bytes.=$part;}
    return $bytes;
}

function backup_password(string $path, string $root): string {
    $resolved=realpath($path);
    if(!$resolved||!is_file($resolved)||backup_inside($resolved,$root)||filesize($resolved)>4096)throw new RuntimeException('BACKUP_PASSWORD_FILE_INVALID');
    $password=@file_get_contents($resolved);
    if(!is_string($password))throw new RuntimeException('BACKUP_PASSWORD_FILE_INVALID');
    $password=rtrim($password,"\r\n");
    if(strlen($password)<16||strlen($password)>1024)throw new RuntimeException('BACKUP_PASSWORD_LENGTH');
    return $password;
}

function backup_inside(string $path, string $root): bool {
    $normalize=static function(string $value): string {$value=rtrim(str_replace('\\','/',$value),'/');return PHP_OS_FAMILY==='Windows'?strtolower($value):$value;};
    $path=$normalize($path);$root=$normalize($root);
    return $path===$root||str_starts_with($path,$root.'/');
}

function backup_new_path(string $path, string $root): string {
    $parent=realpath(dirname($path));$name=basename($path);
    if(!$parent||!is_dir($parent)||in_array($name,['','.','..'],true)||str_contains($name,':'))throw new RuntimeException('BACKUP_PATH_INVALID');
    $resolved=$parent.DIRECTORY_SEPARATOR.$name;
    if(backup_inside($resolved,$root))throw new RuntimeException('BACKUP_PATH_MUST_BE_OUTSIDE_WEBROOT');
    if(file_exists($resolved)||is_link($resolved))throw new RuntimeException('BACKUP_DESTINATION_EXISTS');
    return $resolved;
}

function backup_derive_key(#[SensitiveParameter] string $password, string $salt): string {
    backup_require_crypto();
    return sodium_crypto_pwhash(32,$password,$salt,3,67108864,SODIUM_CRYPTO_PWHASH_ALG_ARGON2ID13);
}

final class QslBackupWriter {
    private $file;
    private string $state;
    private bool $finished=false;

    public function __construct(string $path, #[SensitiveParameter] string $password) {
        backup_require_crypto();$salt=random_bytes(16);$key=backup_derive_key($password,$salt);
        [$this->state,$header]=sodium_crypto_secretstream_xchacha20poly1305_init_push($key);sodium_memzero($key);
        $this->file=@fopen($path,'xb');
        if(!$this->file)throw new RuntimeException('BACKUP_CREATE_FAILED');
        @chmod($path,0600);
        try{backup_write_bytes($this->file,"QSLBK1\n".$salt.$header);}
        catch(Throwable $error){fclose($this->file);$this->file=null;@unlink($path);throw $error;}
    }

    public function record(array $record, bool $final=false): void {
        if($this->finished)throw new RuntimeException('BACKUP_ALREADY_FINISHED');
        $plain=json_encode($record,JSON_THROW_ON_ERROR|JSON_UNESCAPED_SLASHES);
        if(strlen($plain)>67108864)throw new RuntimeException('BACKUP_RECORD_TOO_LARGE');
        $cipher=sodium_crypto_secretstream_xchacha20poly1305_push($this->state,$plain,'QSLBK1',$final?SODIUM_CRYPTO_SECRETSTREAM_XCHACHA20POLY1305_TAG_FINAL:SODIUM_CRYPTO_SECRETSTREAM_XCHACHA20POLY1305_TAG_MESSAGE);
        backup_write_bytes($this->file,pack('N',strlen($cipher)).$cipher);
        if($final){if(!fflush($this->file)||(function_exists('fsync')&&!fsync($this->file)))throw new RuntimeException('BACKUP_WRITE_FAILED');$this->finished=true;}
    }

    public function __destruct() {
        if(is_resource($this->file))fclose($this->file);
        if(isset($this->state))sodium_memzero($this->state);
    }
}

function backup_records(string $path, #[SensitiveParameter] string $password): Generator {
    backup_require_crypto();$file=@fopen($path,'rb');
    if(!$file)throw new RuntimeException('BACKUP_OPEN_FAILED');
    try {
        if(!flock($file,LOCK_SH|LOCK_NB))throw new RuntimeException('BACKUP_FILE_BUSY');
        if(backup_read_bytes($file,7)!=="QSLBK1\n")throw new RuntimeException('BACKUP_FORMAT_UNSUPPORTED');
        $salt=backup_read_bytes($file,16);$header=backup_read_bytes($file,24);$key=backup_derive_key($password,$salt);
        $state=sodium_crypto_secretstream_xchacha20poly1305_init_pull($header,$key);sodium_memzero($key);
        while(true){
            $length=unpack('N',backup_read_bytes($file,4))[1];
            if($length<17||$length>67108881)throw new RuntimeException('BACKUP_RECORD_INVALID');
            $opened=sodium_crypto_secretstream_xchacha20poly1305_pull($state,backup_read_bytes($file,$length),'QSLBK1');
            if($opened===false)throw new RuntimeException('BACKUP_PASSWORD_OR_INTEGRITY_FAILED');
            [$plain,$tag]=$opened;$record=json_decode($plain,true,64,JSON_THROW_ON_ERROR);
            if(!is_array($record))throw new RuntimeException('BACKUP_RECORD_INVALID');
            if($tag===SODIUM_CRYPTO_SECRETSTREAM_XCHACHA20POLY1305_TAG_FINAL){
                if(($record['type']??'')!=='end'||fread($file,1)!=='')throw new RuntimeException('BACKUP_TRAILING_OR_FINAL_INVALID');
                yield $record;return;
            }
            if($tag!==SODIUM_CRYPTO_SECRETSTREAM_XCHACHA20POLY1305_TAG_MESSAGE||($record['type']??'')==='end')throw new RuntimeException('BACKUP_FINAL_MISSING');
            yield $record;
        }
    } finally {
        if(isset($state))sodium_memzero($state);
        flock($file,LOCK_UN);fclose($file);
    }
}
