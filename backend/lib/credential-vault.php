<?php
declare(strict_types=1);
function vault_public_key(?string $root=null): string {
    $key=@file_get_contents(($root??dirname(__DIR__,2)).'/backend/tenant-config/super-public.pem');
    if(!is_string($key))throw new RuntimeException('VAULT_PUBLIC_KEY_MISSING');
    $resource=openssl_pkey_get_public($key);$details=$resource?openssl_pkey_get_details($resource):false;
    $der=$details?base64_decode(preg_replace('/-----[^-]+-----|\s+/','',$details['key']),true):false;
    if(!$details||$details['type']!==OPENSSL_KEYTYPE_RSA||$der===false||!hash_equals('7d2731d31fef83c2efb06d5de8041c587574d82cf3aa45b2cf5dc4e915f5f7b6',hash('sha256',$der)))throw new RuntimeException('VAULT_KEY_PIN_MISMATCH');
    return $details['key'];
}
function vault_key_id(?string $root=null): string {vault_public_key($root);return '7d2731d31fef83c2efb06d5de8041c587574d82cf3aa45b2cf5dc4e915f5f7b6';}
function vault_initialize(string $root,PDO $pdo): void {
    $path=$root.'/backend/tenant-config/.vault-runtime.php';
    if(is_file($path)){
        $value=require $path;$raw=is_string($value)?base64_decode($value,true):false;
        if($raw===false||strlen($raw)!==32)throw new RuntimeException('已有运行密钥无效，请从备份恢复，不可覆盖。');
        return;
    }
    if((int)$pdo->query("SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='qsl_recovery_mail'")->fetchColumn()>0&&(int)$pdo->query('SELECT COUNT(*) FROM qsl_recovery_mail')->fetchColumn()>0)throw new RuntimeException('已有加密邮件但运行密钥缺失，请从备份恢复，不可重新生成。');
    $file=@fopen($path,'x');if(!$file)throw new RuntimeException('无法初始化运行密钥，目录不可写或正在初始化。');
    $content='<?php return '.var_export(base64_encode(random_bytes(32)),true).';';
    try{if(fwrite($file,$content)!==strlen($content))throw new RuntimeException('运行密钥写入不完整。');fflush($file);}finally{fclose($file);}
    @chmod($path,0400);
}
function vault_runtime_key(?string $root=null): string {
    $path=($root??dirname(__DIR__,2)).'/backend/tenant-config/.vault-runtime.php';
    if(!is_file($path))throw new RuntimeException('VAULT_RUNTIME_KEY_NOT_INITIALIZED');
    $value=require $path;$raw=is_string($value)?base64_decode($value,true):false;
    if($raw===false||strlen($raw)!==32)throw new RuntimeException('VAULT_RUNTIME_KEY_INVALID');
    return $raw;
}
function vault_encrypt_bytes(#[SensitiveParameter] string $plain,#[SensitiveParameter] string $key,string $aad): string {
    if(strlen($key)!==32)throw new RuntimeException('VAULT_KEY_LENGTH');
    $iv=random_bytes(12);$tag='';$cipher=openssl_encrypt($plain,'aes-256-gcm',$key,OPENSSL_RAW_DATA,$iv,$tag,$aad,16);
    if($cipher===false)throw new RuntimeException('VAULT_ENCRYPT_FAILED');
    return base64_encode($iv.$tag.$cipher);
}
function vault_decrypt_bytes(#[SensitiveParameter] string $cipher,#[SensitiveParameter] string $key,string $aad): string {
    $raw=base64_decode($cipher,true);
    if(strlen($key)!==32||$raw===false||strlen($raw)<28)throw new RuntimeException('VAULT_ENVELOPE_INVALID');
    $plain=openssl_decrypt(substr($raw,28),'aes-256-gcm',$key,OPENSSL_RAW_DATA,substr($raw,0,12),substr($raw,12,16),$aad);
    if($plain===false)throw new RuntimeException('VAULT_AUTHENTICATION_FAILED');return $plain;
}
function vault_seal(string $owner,#[SensitiveParameter] array $data,?string $root=null): string {
    $kid=vault_key_id($root);$dek=random_bytes(32);$aad='qsl-vault:v1:'.$owner.':'.$kid;
    if(!openssl_public_encrypt($dek,$wrapped,vault_public_key($root),OPENSSL_PKCS1_OAEP_PADDING))throw new RuntimeException('VAULT_RECOVERY_WRAP_FAILED');
    return json_encode(['v'=>1,'owner'=>$owner,'kid'=>$kid,'payload'=>vault_encrypt_bytes(json_encode($data,JSON_THROW_ON_ERROR),$dek,$aad),'runtime'=>vault_encrypt_bytes($dek,vault_runtime_key($root),$aad.':runtime'),'recovery'=>base64_encode($wrapped)],JSON_THROW_ON_ERROR);
}
function vault_open(string $owner,#[SensitiveParameter] string $envelope,#[SensitiveParameter] ?string $privateKey=null,?string $root=null): array {
    $e=json_decode($envelope,true,32,JSON_THROW_ON_ERROR);$kid=vault_key_id($root);
    if(($e['v']??null)!==1||($e['owner']??null)!==$owner||($e['kid']??null)!==$kid)throw new RuntimeException('VAULT_IDENTITY_MISMATCH');
    $aad='qsl-vault:v1:'.$owner.':'.$kid;
    if($privateKey===null)$dek=vault_decrypt_bytes($e['runtime'],vault_runtime_key($root),$aad.':runtime');
    else {
        $key=openssl_pkey_get_private($privateKey);$details=$key?openssl_pkey_get_details($key):false;
        if(!$details||!hash_equals(vault_public_key($root),$details['key']))throw new RuntimeException('VAULT_PRIVATE_KEY_MISMATCH');
        $wrapped=base64_decode($e['recovery'],true);
        if($wrapped===false||!openssl_private_decrypt($wrapped,$dek,$key,OPENSSL_PKCS1_OAEP_PADDING))throw new RuntimeException('VAULT_RECOVERY_FAILED');
    }
    return json_decode(vault_decrypt_bytes($e['payload'],$dek,$aad),true,32,JSON_THROW_ON_ERROR);
}
