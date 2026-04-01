<?php
declare(strict_types=1);
function postmark_rate_limit(PDO $pdo,string $scope,string $method): void {
    $now=time();$key=hash('sha256',$scope.':'.$method.':'.($_SERVER['REMOTE_ADDR']??''));
    $pdo->prepare('INSERT INTO postmark_request_limits(client_hash,window_start,attempts) VALUES(?,?,1) ON DUPLICATE KEY UPDATE attempts=IF(window_start<?,1,attempts+1),window_start=IF(window_start<?,VALUES(window_start),window_start)')->execute([$key,$now,$now-900,$now-900]);
    $s=$pdo->prepare('SELECT attempts FROM postmark_request_limits WHERE client_hash=?');$s->execute([$key]);if((int)$s->fetchColumn()>($method==='POST'?20:120)){header('Retry-After:900');json_response(['error'=>'请求过于频繁，请稍后重试。'],429);}
}
