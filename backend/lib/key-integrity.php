<?php
declare(strict_types=1);
function qsl_key_integrity(string $root): void {
    $dir=$root.'/backend/tenant-config/';
    $ssh=@file_get_contents($dir.'super-public.ssh');
    $pem=@file_get_contents($dir.'super-public.pem');
    if(!is_string($ssh)||!is_string($pem)||!hash_equals('e4717b66948feaa57755a91ffe818a013e16ec0392b7065fb5a8014ead76fc17',hash('sha256',trim($ssh)))||!hash_equals('95392716a9dca3a877424efceb7cb33c8d25dee85c0e17f43c373696098efda1',hash('sha256',str_replace("\r\n","\n",trim($pem)))))throw new RuntimeException('QSL_KEY_INTEGRITY_FAILED');
    $key=openssl_pkey_get_public($pem);$details=$key?openssl_pkey_get_details($key):false;
    if(!$details||$details['type']!==OPENSSL_KEYTYPE_RSA||$details['bits']!==2048)throw new RuntimeException('QSL_KEY_TYPE_FAILED');
    $parts=preg_split('/\s+/',trim($ssh));$blob=base64_decode($parts[1]??'',true);
    if($blob===false||!hash_equals('x4/E3IIj65QsPfe1bZWlo2l/dsJt7T4+870XQMkQ8MQ',rtrim(base64_encode(hash('sha256',$blob,true)),'=')))throw new RuntimeException('QSL_KEY_FINGERPRINT_FAILED');
}
function qsl_guard_startup(string $root): void {
    try{qsl_key_integrity($root);}catch(Throwable $e){
        error_log('QSL security stop: public key integrity verification failed');
        if(PHP_SAPI==='cli')throw new RuntimeException('QSL_KEY_INTEGRITY_FAILED');
        http_response_code(503);header('Content-Type: application/json; charset=utf-8');header('Cache-Control: no-store');
        echo json_encode(['error'=>'公钥完整性校验失败，系统已停止。请核对部署文件并恢复绑定公钥。','code'=>'QSL_KEY_INTEGRITY_FAILED'],JSON_UNESCAPED_UNICODE);exit;
    }
}
