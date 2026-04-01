<?php
declare(strict_types=1);
require __DIR__ . '/../lib/bootstrap.php';
handle_cors();
header('Cache-Control: no-store');
require_admin();
if ($_SERVER['REQUEST_METHOD'] !== 'GET') json_response(['error'=>'仅支持 GET。'],405);
if (empty(app_config()['app']['admin_password_hash'])) json_response(['error'=>'当前模式不支持账号安全记录。'],409);
$before = $_GET['before'] ?? null;
if ($before !== null && (!is_string($before) || !ctype_digit($before) || filter_var($before,FILTER_VALIDATE_INT,['options'=>['min_range'=>1]]) === false)) json_response(['error'=>'分页参数无效。'],422);
try {
    $pdo=db();$account=admin_account($pdo,app_config()['app']);
    $sql='SELECT id,event,affected_count,created_at FROM admin_security_events WHERE install_version=?';
    $params=[$account['install_version']];
    if ($before !== null) {$sql.=' AND id<?';$params[]=$before;}
    $stmt=$pdo->prepare($sql.' ORDER BY id DESC LIMIT 51');$stmt->execute($params);$rows=$stmt->fetchAll(PDO::FETCH_ASSOC);
    $more=count($rows)>50;$rows=array_slice($rows,0,50);
    foreach ($rows as &$row) {$row['id']=(string)$row['id'];$row['affected_count']=(int)$row['affected_count'];$row['created_at']=str_replace(' ','T',$row['created_at']).'Z';}unset($row);
    json_response(['data'=>['events'=>$rows,'next_cursor'=>$more?$rows[count($rows)-1]['id']:null]]);
} catch(Throwable $error) {
    error_log('Security event read failed: '.get_class($error));
    json_response(['error'=>'安全记录暂时无法读取，请稍后重试。'],503);
}
