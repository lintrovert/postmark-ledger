<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
ini_set('display_errors','0');
if(($argv[1]??'')==='--help'){echo "Usage: php backend/cli/recovery-mail.php [--limit=20|--drain]\nAutomatically launched by recovery requests; --drain also handles scheduled retries.\n";exit(0);}
define('QSL_RECOVERY_CONTEXT',true);
try {
    $limit=20;
    $drain=(bool)preg_match('/^--drain(?:=([a-f0-9]{32}))?$/D',$argv[1]??'',$drainMatch);
    if(count($argv)>2||(!$drain&&isset($argv[1])&&!preg_match('/^--limit=([1-9][0-9]?|100)$/D',$argv[1],$match)))throw new RuntimeException('Invalid arguments');
    if(isset($match[1]))$limit=(int)$match[1];
    require __DIR__.'/../lib/bootstrap.php';
    require_once __DIR__.'/../lib/password-recovery.php';
    require_once __DIR__.'/../lib/mailer.php';
    if(!empty($drainMatch[1])){
        $ticket=__DIR__.'/../.recovery-start-'.$drainMatch[1].'.php';
        $ack=@fopen($ticket,'r+b');if(!$ack)throw new RuntimeException('Launch expired');
        fseek($ack,0,SEEK_END);fwrite($ack,'ready');fflush($ack);fclose($ack);
    }
    if(empty(app_config()['mail']['enabled']))throw new RuntimeException('Mail disabled');
    if($drain){require_once __DIR__.'/../lib/recovery-dispatch.php';$result=recovery_auto_drain();}
    else $result=recovery_run_mail(platform_db(),'send_site_mail',$limit);
    echo json_encode($result,JSON_THROW_ON_ERROR)."\n";exit($result['failed']?1:0);
} catch(Throwable $error){error_log('Recovery mail worker failed: '.get_class($error));fwrite(STDERR,"Recovery mail worker failed; check PHP error log, database and mail configuration.\n");exit(1);}
