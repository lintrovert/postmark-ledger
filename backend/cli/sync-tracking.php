<?php
declare(strict_types=1);
if (PHP_SAPI!=='cli') exit(1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/pooling.php';
require_once __DIR__.'/../lib/tracking.php';

function tracking_cycle(): void {
    $root=platform_db();
    $s=tracking_settings($root);
    if (!$s['auto_enabled'] || $s['provider']==='') return;
    $owners=$root->query("SELECT id FROM qsl_platform_users WHERE status='active' AND database_name<>''")->fetchAll(PDO::FETCH_COLUMN);
    foreach (array_merge(['root'],$owners) as $owner) {
        try {
            $db=pool_owner_connection($owner);
            if ($owner!=='root') {
                $cfg=$GLOBALS['platform_root_config']['db']; $cfg['database']=platform_user($owner)['database_name'];
                qsl_schema_cached($db,dirname(__DIR__,2),$cfg);
            }
            foreach (['outbound','return','batch'] as $leg) {
                [$source,$table,$key,$carrier,$number,$done]=tracking_leg($leg);
                $kind=$leg==='batch'?'':"l.record_kind='postmark' AND ";
                $prefixes=$s['plain_prefixes'];
                $params=[time()-60*$s['interval_minutes']];
                $sql="SELECT l.id FROM $source l LEFT JOIN $table c ON c.$key=l.id
                    WHERE {$kind}l.sent_date IS NOT NULL AND l.$done IS NULL AND l.$number<>''
                    AND (c.$key IS NULL OR (c.delivered=0 AND c.attempted<=?))";
                if ($prefixes!=='') {
                    $sql.=" AND NOT (l.$carrier='china-post' AND l.$number REGEXP '^[0-9]{13}$' AND l.$number REGEXP ?)";
                    $params[]='^('.str_replace(',','|',$prefixes).')';
                }
                $q=$db->prepare($sql.' ORDER BY COALESCE(c.attempted,0),l.id LIMIT 10');
                $q->execute($params);
                foreach ($q->fetchAll(PDO::FETCH_COLUMN) as $id) {
                    $latest=tracking_settings($root);
                    if (!$latest['auto_enabled'] || $latest['provider']!==$s['provider']) return;
                    try { tracking_refresh($db,(int)$id,$latest,true,null,$leg); }
                    catch (InvalidArgumentException $e) { continue; }
                    catch (Throwable $e) { error_log('Tracking provider request failed.'); }
                }
            }
        } catch (Throwable $e) { error_log('Tracking queue temporarily unavailable.'); }
    }
}
$watch=in_array('--watch',$argv,true);
do {
    try {
        $GLOBALS['qsl_operations_lock']??=new QslOperationsLock(dirname(__DIR__,2));
        tracking_cycle();
    } catch (Throwable $e) {
        if (!$watch) { fwrite(STDERR,"Tracking worker unavailable.\n"); exit(1); }
    } finally { unset($GLOBALS['qsl_operations_lock']); }
    if ($watch) sleep(60);
} while ($watch);
