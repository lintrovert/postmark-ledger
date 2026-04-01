<?php
declare(strict_types=1);

function recovery_cli_binary(): ?string
{
    $configured=app_config()['app']['recovery_php_cli']??'';
    $candidates=$configured!==''?[$configured]:[PHP_BINDIR.DIRECTORY_SEPARATOR.(PHP_OS_FAMILY==='Windows'?'php.exe':'php'),'/usr/bin/php','/usr/local/bin/php'];
    if($configured===''&&in_array(PHP_SAPI,['cli','cli-server'],true))array_unshift($candidates,PHP_BINARY);
    foreach(array_unique($candidates) as $path){$real=is_string($path)?realpath($path):false;if($real&&is_file($real)&&is_executable($real))return $real;}
    return null;
}

function recovery_dispatch_start(): string
{
    if((app_config()['app']['recovery_delivery']??'auto')==='manual')return 'manual';
    $binary=recovery_cli_binary();$script=dirname(__DIR__).'/cli/recovery-mail.php';
    if($binary&&function_exists('proc_open')&&is_file($script)){
        $ticketPath=null;
        try {
            $ticket=bin2hex(random_bytes(16));$ticketPath=dirname(__DIR__).'/.recovery-start-'.$ticket.'.php';
            $file=@fopen($ticketPath,'x');if(!$file)throw new RuntimeException('RECOVERY_LAUNCH_NOT_WRITABLE');
            fwrite($file,'<?php exit; ?>');fclose($file);@chmod($ticketPath,0600);
            if(PHP_OS_FAMILY==='Windows'){
                $powershell=(getenv('SystemRoot')?:'C:\\Windows').'\\System32\\WindowsPowerShell\\v1.0\\powershell.exe';
                if(!is_file($powershell)||!function_exists('iconv'))throw new RuntimeException('RECOVERY_LAUNCH_UNAVAILABLE');
                $quote=static fn(string $s): string=>"'".str_replace("'","''",$s)."'";
                $arguments='"'.str_replace('"','\\"',$script).'" --drain='.$ticket;
                $command='$ErrorActionPreference = "Stop"; try { Start-Process -FilePath '.$quote($binary).' -ArgumentList '.$quote($arguments).' -WindowStyle Hidden; exit 0 } catch { exit 1 }';
                $encoded=base64_encode(iconv('UTF-8','UTF-16LE',$command));
                $args=[$powershell,'-NoProfile','-NonInteractive','-EncodedCommand',$encoded];$null='NUL';
            }else{
                $args=['/bin/sh','-c','nohup '.escapeshellarg($binary).' '.escapeshellarg($script).' --drain='.$ticket.' </dev/null >/dev/null 2>&1 &'];$null='/dev/null';
            }
            $process=@proc_open($args,[0=>['file',$null,'r'],1=>['file',$null,'a'],2=>['file',$null,'a']],$pipes,dirname(__DIR__,2),null,['bypass_shell'=>true]);
            if(is_resource($process)&&proc_close($process)===0){
                $until=microtime(true)+3;
                do {if(@file_get_contents($ticketPath)==='<?php exit; ?>ready')return 'process';usleep(25000);}while(microtime(true)<$until);
            }
        }catch(Throwable $error){error_log('Recovery automatic launch failed: '.get_class($error));}
        finally{if($ticketPath!==null&&is_file($ticketPath))@unlink($ticketPath);}
    }
    $lock=dirname(__DIR__).'/.recovery-worker.php';
    $writable=is_file($lock)?is_writable($lock):is_writable(dirname(__DIR__));
    return function_exists('fastcgi_finish_request')&&$writable?'fpm':'unavailable';
}

function recovery_auto_drain(int $maxSeconds=900): array
{
    require_once __DIR__.'/password-recovery.php';
    require_once __DIR__.'/mailer.php';
    ignore_user_abort(true);@set_time_limit(0);
    $path=dirname(__DIR__).'/.recovery-worker.php';
    if(is_link($path))throw new RuntimeException('RECOVERY_WORKER_LOCK_INVALID');
    $handle=@fopen($path,'c+');if(!$handle)throw new RuntimeException('RECOVERY_WORKER_LOCK_UNAVAILABLE');@chmod($path,0600);
    $total=['sent'=>0,'failed'=>0,'discarded'=>0,'busy'=>false];
    if(!flock($handle,LOCK_EX|LOCK_NB)){fclose($handle);$total['busy']=true;return $total;}
    $deadline=microtime(true)+max(1,min(900,$maxSeconds));
    try {
        do {
            $guard=null;$next=null;
            try {
                $guard=$GLOBALS['qsl_operations_lock']??new QslOperationsLock(dirname(__DIR__,2));
                if(empty(app_config()['mail']['enabled']))break;
                $pdo=platform_db();$result=recovery_run_mail($pdo,'send_site_mail',1);
                foreach(['sent','failed','discarded'] as $key)$total[$key]+=$result[$key];
                $next=$pdo->query('SELECT MIN(next_attempt) FROM '.recovery_root_table('qsl_recovery_mail'))->fetchColumn();
                if($next===null||$next===false){
                    flock($handle,LOCK_UN);
                    $next=$pdo->query('SELECT MIN(next_attempt) FROM '.recovery_root_table('qsl_recovery_mail'))->fetchColumn();
                    if($next===null||$next===false||!flock($handle,LOCK_EX|LOCK_NB))break;
                }
            }catch(RuntimeException $error){
                if($error->getMessage()!=='QSL_MAINTENANCE_BUSY')throw $error;
                $next=time()+2;
            }finally{unset($GLOBALS['qsl_operations_lock']);unset($guard);}
            $wait=max(0,min(2,(int)$next-time()));if($wait)usleep($wait*1000000);else usleep(100000);
        }while(microtime(true)<$deadline);
        return $total;
    }finally{flock($handle,LOCK_UN);fclose($handle);}
}
