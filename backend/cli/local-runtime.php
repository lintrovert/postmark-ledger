<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
ini_set('display_errors','0');
$root=dirname(__DIR__,2);$action=$argv[1]??'check';
try{
    if(!in_array($action,['check','database','shutdown'],true))throw new RuntimeException('LOCAL_ACTION_INVALID');
    $required=['pdo_mysql','openssl','sodium','gd','mbstring','curl','session'];
    $missing=array_values(array_filter($required,fn($name)=>!extension_loaded($name)));
    if($missing){echo json_encode(['ok'=>false,'code'=>'LOCAL_EXTENSIONS_MISSING','missing'=>$missing],JSON_THROW_ON_ERROR)."\n";exit(1);}
    require_once $root.'/backend/lib/key-integrity.php';qsl_key_integrity($root);
    $openssl=getenv('OPENSSL_CONF');if(!$openssl||!is_file($openssl))throw new RuntimeException('LOCAL_OPENSSL_CONFIG_MISSING');
    if($action==='check'){echo json_encode(['ok'=>true,'extensions'=>$required,'installed'=>is_file($root.'/backend/install.lock')],JSON_THROW_ON_ERROR)."\n";exit;}
    // Load credentials only through the existing encrypted configuration. Never print them.
    $configPath=$root.'/backend/config.php';$db=is_file($configPath)?(require $configPath)['db']:['host'=>'127.0.0.1','port'=>3306,'username'=>getenv('POSTMARK_DB_USER')?:'root','password'=>getenv('POSTMARK_DB_PASSWORD')?:''];
    if(!in_array(strtolower($db['host']??''),['127.0.0.1','localhost','::1'],true)||(int)($db['port']??3306)!==3306)throw new RuntimeException('LOCAL_DATABASE_TARGET_INVALID');
    $pdo=new PDO('mysql:host=127.0.0.1;port=3306;charset=utf8mb4',$db['username'],$db['password'],[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_TIMEOUT=>3]);
    if($action==='database'){
        $pdo->query('SELECT 1')->fetchColumn();
        if(isset($db['database'])){$s=$pdo->prepare('SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?');$s->execute([$db['database']]);if(!$s->fetchColumn())throw new RuntimeException('LOCAL_DATABASE_NOT_FOUND');}
    }else{
        // This is called only after the service script verifies ownership, PID and listening port.
        if(($argv[2]??'')!=='--owned-process-confirmed')throw new RuntimeException('LOCAL_SHUTDOWN_CONFIRMATION_REQUIRED');
        $pdo->exec('SHUTDOWN');
    }
    echo json_encode(['ok'=>true,'action'=>$action],JSON_THROW_ON_ERROR)."\n";
}catch(Throwable $e){
    $code=$e instanceof PDOException?($action==='shutdown'?'LOCAL_DATABASE_SHUTDOWN_FAILED':'LOCAL_DATABASE_UNAVAILABLE'):$e->getMessage();
    if(!preg_match('/^[A-Z][A-Z0-9_]{1,100}$/D',$code))$code='LOCAL_RUNTIME_FAILED';
    echo json_encode(['ok'=>false,'code'=>$code],JSON_THROW_ON_ERROR)."\n";exit(1);
}
