<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/stamp-atlas.php';
require_once __DIR__.'/../lib/image-processing.php';
handle_cors();header('Cache-Control: no-store');
$public=isset($_GET['public']);
if($public){
    if($_SERVER['REQUEST_METHOD']!=='GET'||($_GET['view']??'shared')!=='shared') json_response(['error'=>'公开地图只提供已通过资料。'],403);
}else require_admin();
$perms=postmark_permissions();if(!$perms['cards'])json_response(['error'=>'没有邮戳地图权限。'],403);
$owner=$GLOBALS['platform_tenant']['id']??'root';$admin=!$public && $owner==='root';
try{
    $pdo=db();$shared=atlas_shared_table();
    $policy=member_qualified_table($GLOBALS['platform_root_config']['db']['database'],'postmark_atlas_policy');
    $reviews=member_qualified_table($GLOBALS['platform_root_config']['db']['database'],'postmark_atlas_reviews');
    $guestOpen=(bool)$pdo->query("SELECT guest_open FROM $policy WHERE id=1")->fetchColumn();
    if($public && !$guestOpen)json_response(['error'=>'管理员尚未开放访客邮戳地图。'],403);
    if($_SERVER['REQUEST_METHOD']==='GET'){
        if(($_GET['view']??'')==='review'&&!$admin)json_response(['error'=>'仅管理员可审核共享邮戳。'],403);
        if(isset($_GET['history'])){
            if(!$admin)json_response(['error'=>'仅管理员可查看审核记录。'],403);
            $id=atlas_text($_GET,'id',32);
            if($id!=='' && !preg_match('/^[a-f0-9]{32}$/D',$id))throw new InvalidArgumentException('邮戳编号无效。');
            $notes=atlas_review_table('postmark_atlas_review_notes');
            $before=filter_var($_GET['before']??PHP_INT_MAX,FILTER_VALIDATE_INT,['options'=>['min_range'=>1]]);
            if(!$before)throw new InvalidArgumentException('审核记录页码无效。');
            $q=$pdo->prepare("SELECT r.id,r.stamp_id,r.revision,r.review_source,r.decision,r.created_at,n.reason_code FROM $reviews r
                LEFT JOIN $notes n ON n.review_id=r.id WHERE ".($id!==''?'r.stamp_id=? AND ':'')."r.id<? ORDER BY r.id DESC LIMIT 21");
            $q->execute($id!==''?[$id,$before]:[$before]);$events=$q->fetchAll(PDO::FETCH_ASSOC);
            json_response(['data'=>['events'=>array_slice($events,0,20),'more'=>count($events)>20]]);
        }
        if(isset($_GET['areas']))json_response(['data'=>spb_areas()]);
        if(isset($_GET['image'])&&!$perms['gallery'])json_response(['error'=>'没有戳图访问权限。'],403);
        if(isset($_GET['basemap'])){
            if($public){require_once __DIR__.'/../lib/rate-limit.php';postmark_rate_limit(platform_db(),'atlas-map','GET');}
            atlas_basemap($_GET);
        }
        $data=atlas_reader($pdo,$_GET,$owner,$admin);
        if(isset($_GET['map'])) {
            if($public){require_once __DIR__.'/../lib/rate-limit.php';postmark_rate_limit(platform_db(),'atlas-map','GET');}
            atlas_map($data['rows']);
        }
        json_response(['data'=>$data+['guest_open'=>$guestOpen,'editable'=>!$public && $perms['manage_records'],'removable'=>!$public && $perms['remove_records'],'gallery'=>$perms['gallery']]]);
    }
    if($_SERVER['REQUEST_METHOD']!=='POST')json_response(['error'=>'请求方式无效。'],405);
    $in=$_POST?:read_json();$action=$in['action']??'save';
    $id=atlas_text($in,'id',32);$rev=filter_var($in['revision']??0,FILTER_VALIDATE_INT);
    if($action==='policy'){
        if(!$admin)json_response(['error'=>'仅管理员可设置访客权限。'],403);
        if(!is_bool($in['guest_open']??null))throw new InvalidArgumentException('公开开关无效。');
        $pdo->prepare("INSERT INTO $policy(id,guest_open) VALUES(1,?) ON DUPLICATE KEY UPDATE guest_open=VALUES(guest_open)")->execute([(int)$in['guest_open']]);
    }elseif(in_array($action,['approve','reject','revoke'],true)){
        if(!$admin)json_response(['error'=>'仅管理员可审核共享邮戳。'],403);
        $reason=$in['reason_code']??'other';
        if($action!=='approve' && !in_array($reason,ATLAS_REVIEW_REASONS,true))throw new InvalidArgumentException('请选择有效的审核原因。');
        $pdo->beginTransaction();
        $q=$pdo->prepare("UPDATE $shared SET visibility=? WHERE id=? AND revision=? AND visibility=?");
        $q->execute([$action==='approve'?'approved':'rejected',$id,$rev,$action==='revoke'?'approved':'pending']);if(!$q->rowCount())throw new DomainException('投稿已变更，请重新核对。');
        $pdo->prepare("INSERT INTO $reviews(stamp_id,revision,actor,review_source,decision,created_at) VALUES(?,?,'root','manual',?,UTC_TIMESTAMP())")->execute([$id,$rev,$action]);
        if($action!=='approve'){
            $reviewId=$pdo->lastInsertId();
            $notes=atlas_review_table('postmark_atlas_review_notes');
            $pdo->prepare("INSERT INTO $notes(review_id,reason_code) VALUES(?,?)")->execute([$reviewId,$reason]);
        }
        $pdo->commit();
    }else{
        if(!$perms['manage_records']||($action==='delete'&&!$perms['remove_records']))json_response(['error'=>'没有此操作权限。'],403);
        if(!in_array($action,['save','resubmit','delete'],true))throw new InvalidArgumentException('操作无效。');
        if($action==='resubmit' && $id==='')throw new InvalidArgumentException('请选择要重新投稿的记录。');
        $photo=null;
        if(isset($_FILES['photo'])&&$_FILES['photo']['error']!==UPLOAD_ERR_NO_FILE){
            if(!$perms['gallery'])json_response(['error'=>'没有上传戳图的权限。'],403);
            $file=$_FILES['photo'];if($file['error']!==UPLOAD_ERR_OK||$file['size']>8*1024*1024||!is_uploaded_file($file['tmp_name']))throw new InvalidArgumentException('图片上传失败，最多 8 MB。');
            $photo=normalize_qsl_image($file['tmp_name']);
        }
        $pdo->beginTransaction();
        if($id!==''){
            $q=$pdo->prepare('SELECT revision FROM postmark_atlas WHERE id=? AND owner_id=? FOR UPDATE');$q->execute([$id,$owner]);$before=$q->fetchColumn();
            if($before===false||(int)$before!==$rev)throw new DomainException('邮戳已变更或无权修改。');
            if($action!=='delete'){
                $state=$pdo->prepare("SELECT visibility FROM $shared WHERE id=? AND owner_id=? FOR UPDATE");
                $state->execute([$id,$owner]);if($state->fetchColumn()!==($action==='resubmit'?'rejected':'approved')) throw new DomainException('审核状态已变更，请刷新列表。');
            }
        }
        if($action==='delete'){
            if(!$id)throw new InvalidArgumentException('请选择邮戳。');
            $pdo->prepare("DELETE FROM $shared WHERE id=? AND owner_id=?")->execute([$id,$owner]);
            $pdo->prepare('DELETE FROM postmark_atlas WHERE id=? AND owner_id=?')->execute([$id,$owner]);
        }else{
            $data=atlas_data($in);if($photo){$data['photo']=$photo['data'];$data['thumbnail']=$photo['thumb'];}
            if($action==='resubmit' && !$photo){$data['photo']=null;$data['thumbnail']=null;}
            $fields=array_keys($data);
            if($id===''){
                $id=bin2hex(random_bytes(16));
                $pdo->prepare('INSERT INTO postmark_atlas(id,owner_id,updated_at,'.implode(',',$fields).') VALUES(?,?,UTC_TIMESTAMP(),'.implode(',',array_fill(0,count($fields),'?')).')')->execute([$id,$owner,...array_values($data)]);
            }else{
                $pdo->prepare('UPDATE postmark_atlas SET revision=revision+1,updated_at=UTC_TIMESTAMP(),'.implode('=?,',$fields).'=? WHERE id=? AND owner_id=?')->execute([...array_values($data),$id,$owner]);
            }
            $pdo->prepare("DELETE FROM $shared WHERE id=? AND owner_id=?")->execute([$id,$owner]);
            $pdo->prepare("INSERT INTO $shared SELECT * FROM postmark_atlas WHERE id=? AND owner_id=?")->execute([$id,$owner]);
            $pdo->prepare("UPDATE $shared SET visibility='pending' WHERE id=?")->execute([$id]);
            $pdo->prepare("INSERT INTO $reviews(stamp_id,revision,actor,review_source,decision,created_at)
                SELECT id,revision,'system','system','validated',UTC_TIMESTAMP() FROM postmark_atlas WHERE id=? AND owner_id=?")->execute([$id,$owner]);
        }
        $pdo->commit();
    }
    json_response(['data'=>['id'=>$id]]);
}catch(Throwable $e){
    if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();
    if($e instanceof DomainException)json_response(['error'=>$e->getMessage()],409);
    if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);
    json_response(['error'=>isset($_GET['map'])?'高德底图暂不可用，可从戳卡打开网点位置。':'邮戳地图操作未完成，请重试。'],503);
}

