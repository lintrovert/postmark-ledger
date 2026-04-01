<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';require __DIR__.'/../lib/postmark.php';require __DIR__.'/../lib/rate-limit.php';
handle_cors();header('Cache-Control: no-store');header('Referrer-Policy: no-referrer');
try{
    $token=$_GET['token']??'';if(!is_string($token)||!preg_match('/^[a-f0-9]{32}$/D',$token))json_response(['error'=>'签收链接无效。'],400);
    if(!postmark_mode()||!postmark_permissions()['cards'])json_response(['error'=>'此签收入口未开放。'],404);
    $pdo=db();postmark_rate_limit($pdo,'postcard-confirm',$_SERVER['REQUEST_METHOD']);$s=$pdo->prepare("SELECT * FROM postmark_letters WHERE public_token=? AND record_kind='postcard'");$s->execute([$token]);$row=$s->fetch();if(!$row)json_response(['error'=>'没有找到可公开签收的明信片。'],404);
    if($_SERVER['REQUEST_METHOD']==='POST'){
        if(!$row['sent_date'])throw new InvalidArgumentException('此明信片尚未登记寄出，暂不能签收。');
        $input=read_json();$message=$input['message']??'';if(!is_string($message)||mb_strlen($message)>2000)throw new InvalidArgumentException('留言过长。');
        $pdo->prepare("UPDATE postmark_letters SET delivered_date=?,visitor_message=?,revision=revision+1 WHERE public_token=? AND record_kind='postcard' AND delivered_date IS NULL AND sent_date IS NOT NULL")->execute([date('Y-m-d'),trim($message),$token]);$s->execute([$token]);$row=$s->fetch();
    }elseif($_SERVER['REQUEST_METHOD']!=='GET')json_response(['error'=>'不支持的请求方法。'],405);
    $public=array_intersect_key($row,array_flip(['letter_no','postcard_subject','sent_date','delivered_date','visitor_message']));
    if($row['delivered_date']&&!$row['returned_date']){$fallback=$pdo->query('SELECT return_address FROM qsl_owner_settings WHERE id=1')->fetchColumn();$public['return_address']=$row['return_address']?:($fallback?:'');}
    json_response(['data'=>$public]);
}catch(InvalidArgumentException $e){json_response(['error'=>$e->getMessage()],422);}catch(Throwable $e){json_response(['error'=>'签收服务暂不可用。'],503);}
