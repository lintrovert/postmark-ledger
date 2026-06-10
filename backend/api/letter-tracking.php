<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/pooling.php';
require_once __DIR__.'/../lib/tracking.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();
try {
    $actor=pool_owner();
    $owner=$_GET['owner']??$actor;
    $id=filter_var($_GET['id']??0,FILTER_VALIDATE_INT);
    $leg=$_GET['leg']??'outbound';
    if (!is_string($leg)) throw new InvalidArgumentException('物流行程无效。');
    tracking_leg($leg);
    $batch=$_GET['batch_no']??'';
    if (($leg==='batch'?(!is_string($batch) || $batch==='' || strlen($batch)>32):(!$id || $id<1)) || !is_string($owner) || ($owner!=='root' && !preg_match('/^[a-f0-9]{32}$/D',$owner))) throw new InvalidArgumentException('求戳信编号无效。');
    $root=platform_db();
    $s=tracking_settings($root);
    $admin=$actor==='root';
    $member=false;
    $participantView=isset($_GET['participant']);
    if ($participantView || (!$admin && ($owner!==$actor || !postmark_permissions()['cards']))) {
        $identity=pool_claim();
        $batchView=$leg==='batch';
        $q=$root->prepare('SELECT 1 FROM postmark_pool_shares WHERE participant_id=? AND owner=?'.($batchView?' LIMIT 1':' AND letter_id=?'));
        $q->execute($batchView?[$identity,$owner]:[$identity,$owner,$id]);
        $member=(bool)$q->fetchColumn();
        if (!$member) json_response(['error'=>'没有此信件的参与权限。'],403);
    }
    $allow=($admin && !$participantView) || ($member && $s['participant_refresh']);
    $db=pool_owner_connection($owner);
    if ($owner!==$actor && $owner!=='root') {
        $cfg=$GLOBALS['platform_root_config']['db']; $cfg['database']=platform_user($owner)['database_name'];
        qsl_schema_cached($db,dirname(__DIR__,2),$cfg);
    }
    if ($leg==='batch') {
        $q=$db->prepare('SELECT id FROM postmark_dispatch_batches WHERE batch_no=?'.($member?' AND participant_id=?':''));
        $q->execute($member?[$batch,$identity]:[$batch]); $id=(int)$q->fetchColumn();
        if (!$id) json_response(['error'=>'无法查看此寄回批次。'],403);
    }
    if ($_SERVER['REQUEST_METHOD']==='POST') {
        if (!$allow) json_response(['error'=>'当前账号仅可查看物流缓存。'],403);
        tracking_refresh($db,$id,$s,false,null,$leg);
    } elseif ($_SERVER['REQUEST_METHOD']!=='GET') json_response(['error'=>'不支持的操作。'],405);
    json_response(['data'=>tracking_snapshot($db,$id,$s,$allow,$leg,$admin && !$participantView)]);
} catch (InvalidArgumentException $e) { json_response(['error'=>$e->getMessage()],422); }
catch (Throwable $e) { json_response(['error'=>'物流查询失败，请检查接口凭据、额度及单号后重试。'],503); }
