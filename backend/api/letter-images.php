<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require __DIR__.'/../lib/postmark.php';require __DIR__.'/../lib/image-processing.php';
handle_cors();header('Cache-Control: no-store');require_admin();
try{
    if(!postmark_mode()||!postmark_permissions()['gallery'])json_response(['error'=>'没有图片管理权限。'],403);
    $pdo=db();$id=(int)($_GET['id']??0);$letter=(int)($_GET['letter_id']??0);$method=$_SERVER['REQUEST_METHOD'];
    if($method==='GET'&&$id>0){$column=($_GET['size']??'')==='thumb'?'thumbnail':'image_data';$s=$pdo->prepare('SELECT '.$column.' FROM postmark_images WHERE id=?');$s->execute([$id]);$bytes=$s->fetchColumn();if($bytes===false)json_response(['error'=>'图片不存在。'],404);header('Content-Type: image/jpeg');header('X-Content-Type-Options: nosniff');echo $bytes;exit;}
    if($method==='GET'&&isset($_GET['gallery'])){
        if($_GET['gallery']!=='1')throw new InvalidArgumentException('图库参数无效。');
        require_once __DIR__.'/../lib/postmark-gallery.php';json_response(['data'=>postmark_gallery_page($pdo,$_GET)]);
    }
    if($method==='GET'){$s=$pdo->prepare('SELECT id,letter_id,width,height,created_at FROM postmark_images WHERE letter_id=? ORDER BY id');$s->execute([$letter]);json_response(['data'=>$s->fetchAll()]);}
    if($method==='POST'){
        $file=$_FILES['image']??null;if(!$file||$file['error']!==UPLOAD_ERR_OK||$file['size']>8*1024*1024||!is_uploaded_file($file['tmp_name']))throw new InvalidArgumentException('请上传不超过 8MB 的图片。');
        $image=normalize_qsl_image($file['tmp_name']);$pdo->beginTransaction();$row=postmark_get($pdo,$letter,true);if($row['record_kind']==='postmark'&&!$row['returned_date'])throw new InvalidArgumentException('请先登记回收日期。');
        $s=$pdo->prepare('SELECT COUNT(*) FROM postmark_images WHERE letter_id=?');$s->execute([$letter]);if((int)$s->fetchColumn()>=6)throw new InvalidArgumentException('每封求戳信最多 6 张图片。');
        $pdo->prepare('INSERT INTO postmark_images(letter_id,image_data,thumbnail,width,height) VALUES(?,?,?,?,?)')->execute([$letter,$image['data'],$image['thumb'],$image['width'],$image['height']]);$id=(int)$pdo->lastInsertId();$pdo->commit();json_response(['data'=>['id'=>$id]],201);
    }
    if($method==='DELETE'&&$id>0){$pdo->prepare('DELETE FROM postmark_images WHERE id=?')->execute([$id]);json_response(['data'=>['deleted'=>true]]);}
    json_response(['error'=>'操作无效。'],400);
}catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);$message=match($_SERVER['REQUEST_METHOD']??'GET'){'POST'=>'图片处理失败，请检查 GD 和上传限制。','DELETE'=>'图片删除失败，请刷新重试。',default=>'图片读取失败，请刷新重试。'};json_response(['error'=>$message],503);}
