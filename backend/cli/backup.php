<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
ini_set('display_errors','0');
require __DIR__.'/../lib/backup.php';
$root=dirname(__DIR__,2);
try {
    $command=$argv[1]??'help';$options=[];
    foreach(array_slice($argv,2) as $argument){
        if($argument==='--apply'){$options['apply']=true;continue;}
        if(!preg_match('/^--(file|password-file|target-config|files-dir)=(.+)$/D',$argument,$match)||isset($options[$match[1]]))throw new RuntimeException('BACKUP_ARGUMENT_INVALID');
        $options[$match[1]]=$match[2];
    }
    if($command==='help'){
        echo "Postmark encrypted backup (CLI only, local databases only)\n";
        echo "keygen --password-file=NEW_PRIVATE_FILE_OUTSIDE_WEBROOT\n";
        echo "create --file=OUTSIDE_WEBROOT.qslbackup --password-file=PRIVATE_FILE\n";
        echo "verify --file=ARCHIVE --password-file=PRIVATE_FILE\n";
        echo "restore --file=ARCHIVE --password-file=PRIVATE_FILE --target-config=PRIVATE_JSON --files-dir=NEW_EXTERNAL_DIRECTORY --apply\n";
        echo "Requires PDO MySQL, OpenSSL and Sodium. Password: 16-1024 bytes. Never put passwords in arguments.\n";
        echo "Restore refuses existing databases and directories. Configuration files are staged, not activated. Old sessions are cleared.\n";
        exit(0);
    }
    if($command==='keygen'){
        qsl_key_integrity($root);
        if(!isset($options['password-file'])||count($options)!==1)throw new RuntimeException('BACKUP_ARGUMENT_INVALID');
        $path=backup_new_path($options['password-file'],$root);$handle=@fopen($path,'xb');if(!$handle)throw new RuntimeException('BACKUP_PASSWORD_CREATE_FAILED');
        try{@chmod($path,0600);backup_write_bytes($handle,bin2hex(random_bytes(32))."\n");if(!fflush($handle))throw new RuntimeException('BACKUP_PASSWORD_CREATE_FAILED');}finally{fclose($handle);}
        echo json_encode(['status'=>'ok','operation'=>'keygen','password_file'=>$path],JSON_UNESCAPED_SLASHES|JSON_THROW_ON_ERROR)."\n";exit(0);
    }
    if(!in_array($command,['create','verify','restore'],true)||!isset($options['file'],$options['password-file']))throw new RuntimeException('BACKUP_ARGUMENT_INVALID');
    qsl_key_integrity($root);$password=backup_password($options['password-file'],$root);
    if($command==='create')$result=backup_create($root,$options['file'],$password);
    else {
        $input=realpath($options['file']);if(!$input||!is_file($input)||backup_inside($input,$root))throw new RuntimeException('BACKUP_INPUT_MUST_BE_OUTSIDE_WEBROOT');
        if($command==='verify'){$report=backup_verify($input,$password,$root);$result=['databases'=>count($report['manifest']['databases']),'tables'=>$report['tables'],'rows'=>$report['rows'],'files'=>count($report['manifest']['files'])];}
        else {
            if(empty($options['apply'])||!isset($options['target-config'],$options['files-dir']))throw new RuntimeException('RESTORE_CONFIRMATION_AND_TARGET_REQUIRED');
            $path=realpath($options['target-config']);if(!$path||!is_file($path)||backup_inside($path,$root)||filesize($path)>16384)throw new RuntimeException('RESTORE_TARGET_CONFIG_INVALID');
            $target=json_decode(file_get_contents($path),true,16,JSON_THROW_ON_ERROR);
            if(!is_array($target)||array_diff(array_keys($target),['host','port','username','password','ssl_ca'])||!is_string($target['host']??null)||!is_string($target['username']??null)||!is_string($target['password']??null)||!is_int($target['port']??null)||$target['port']<1||$target['port']>65535||isset($target['ssl_ca'])&&!is_string($target['ssl_ca']))throw new RuntimeException('RESTORE_TARGET_CONFIG_INVALID');
            $result=backup_restore($root,$input,$password,$target,$options['files-dir']);
        }
    }
    sodium_memzero($password);echo json_encode(['status'=>'ok','operation'=>$command]+$result,JSON_UNESCAPED_SLASHES|JSON_THROW_ON_ERROR)."\n";
} catch(Throwable $error){
    $code=$error instanceof PDOException?'BACKUP_DATABASE_ERROR':$error->getMessage();
    if(!preg_match('/^[A-Z][A-Z0-9_]{1,100}$/D',$code))$code='BACKUP_OPERATION_FAILED';
    fwrite(STDERR,json_encode(['status'=>'failed','code'=>$code],JSON_THROW_ON_ERROR)."\n");exit(1);
}
