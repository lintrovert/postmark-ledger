<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
$name='postmark_manager';
try {
    $pdo=new PDO('mysql:host=127.0.0.1;port=3306;charset=utf8mb4',getenv('POSTMARK_DB_USER')?:'root',getenv('POSTMARK_DB_PASSWORD')?:'',[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
    $pdo->exec('CREATE DATABASE IF NOT EXISTS `'.$name.'` CHARACTER SET utf8mb4');
    echo "Local database ready: $name. Existing data unchanged. Open /install.php to create tables and your administrator.\n";
}catch(Throwable $error){fwrite(STDERR,"Local database unavailable. Start MySQL and check POSTMARK_DB_USER / POSTMARK_DB_PASSWORD.\n");exit(1);}
