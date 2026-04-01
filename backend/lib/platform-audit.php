<?php
declare(strict_types=1);

function platform_audit_actions(): array {
    return [
        'register'=>'注册账号', 'create'=>'管理员创建账号', 'approve'=>'开通账号',
        'disable'=>'停用账号', 'enable'=>'解除封禁', 'ban'=>'封禁账号', 'ban_expired'=>'临时封禁到期',
        'delete_user'=>'删除账号', 'permissions'=>'修改功能权限', 'grant_invite'=>'修改邀请权限',
        'invite'=>'生成邀请码', 'use_invite'=>'使用邀请码', 'revoke_invite'=>'废弃邀请码',
        'delete_invite'=>'删除邀请码', 'ban_invite'=>'封禁邀请码', 'unban_invite'=>'解封邀请码',
        'invite_expiry'=>'修改邀请码有效期', 'invite_policy'=>'修改邀请策略', 'registration'=>'修改注册开关',
    ];
}

function platform_audit(PDO $pdo, string $actor, string $action, string $target, array $details = []): void {
    if (!isset(platform_audit_actions()[$action]) || !preg_match('/^(root|system|[a-f0-9]{32})$/D', $actor)
        || !preg_match('/^(platform|[a-f0-9]{32}|[a-f0-9]{64})$/D', $target)) {
        throw new InvalidArgumentException('审计记录格式无效。');
    }
    $fields = ['status','until','enabled','days','permissions','method','expires_at'];
    if (array_diff(array_keys($details), $fields)) throw new InvalidArgumentException('审计记录包含不支持的字段。');
    $pdo->prepare('INSERT INTO qsl_platform_audit (actor,action,target,details,created_at) VALUES (?,?,?,?,UTC_TIMESTAMP())')
        ->execute([$actor,$action,$target,json_encode($details,JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE)]);
}

function platform_audit_page(PDO $pdo, array $query): array {
    $action=$query['action']??''; $user=$query['user']??''; $before=$query['before']??'';
    if (!is_string($action) || ($action!=='' && !isset(platform_audit_actions()[$action]))
        || !is_string($user) || ($user!=='' && !preg_match('/^(root|system|[a-f0-9]{32})$/D',$user))
        || !is_string($before) || ($before!=='' && !preg_match('/^[1-9][0-9]{0,18}$/D',$before))) {
        throw new InvalidArgumentException('审计筛选条件无效。');
    }
    $where=[]; $params=[];
    if ($action!=='') {$where[]='a.action=?';$params[]=$action;}
    if ($user!=='') {$where[]='(a.actor=? OR a.target=?)';$params[]=$user;$params[]=$user;}
    if ($before!=='') {$where[]='a.id<?';$params[]=$before;}
    $sql='SELECT a.*,u.username AS actor_name,u.display_name AS actor_display_name,t.username AS target_name,t.display_name AS target_display_name FROM qsl_platform_audit a LEFT JOIN qsl_platform_users u ON u.id=a.actor LEFT JOIN qsl_platform_users t ON t.id=a.target';
    $statement=$pdo->prepare($sql.($where?' WHERE '.implode(' AND ',$where):'').' ORDER BY a.id DESC LIMIT 51');
    $statement->execute($params);$rows=$statement->fetchAll(PDO::FETCH_ASSOC);$more=count($rows)>50;
    if($more)array_pop($rows);
    foreach($rows as &$row){$row['id']=(string)$row['id'];$row['details']=json_decode($row['details'],true,512,JSON_THROW_ON_ERROR);}unset($row);
    return ['items'=>$rows,'next_before'=>$more?end($rows)['id']:null,'actions'=>platform_audit_actions()];
}
