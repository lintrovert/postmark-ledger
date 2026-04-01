<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
require __DIR__.'/../lib/operations-lock.php';
$operations=new QslOperationsLock(dirname(__DIR__,2));
require __DIR__.'/../lib/key-integrity.php';
require __DIR__.'/../lib/credential-vault.php';
qsl_guard_startup(dirname(__DIR__,2));vault_public_key();
$path=__DIR__.'/../tenant-config/.vault-runtime.php';
if(file_exists($path)){fwrite(STDERR,"Runtime key exists; refusing replacement.\n");exit(1);}
$configPath=__DIR__.'/../config.php';if(!is_file($configPath))throw new RuntimeException('Install first to initialize the vault');
$config=require $configPath;$db=$config['db'];
$pdo=new PDO(sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4',$db['host'],$db['port'],$db['database']),$db['username'],$db['password'],[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
require __DIR__.'/../lib/schema.php';ensure_qsl_schema($pdo,dirname(__DIR__,2));vault_initialize(dirname(__DIR__,2),$pdo);
echo "Runtime key initialized without overwriting existing keys. Offline private key was not generated or stored.\n";
