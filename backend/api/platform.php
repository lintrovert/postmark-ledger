<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
handle_cors(); header('Cache-Control: no-store'); require_admin();
try {
    $pdo=platform_db(); $self=$GLOBALS['platform_tenant']??null; $root=!$self; $issuer=$self['id']??'root';
    $inviteAllowed=$root||!empty($self['can_invite']);
    if ($_SERVER['REQUEST_METHOD']==='GET') {
        $users=$root?$pdo->query('SELECT id,username,email,display_name,status,can_invite,ban_until,permissions,created_at FROM qsl_platform_users ORDER BY created_at DESC')->fetchAll():[];
        foreach($users as &$user){$user['permissions']=platform_permissions($user);}unset($user);
        $sql='SELECT i.*,u.username AS issuer_name,u.display_name AS issuer_display_name,r.display_name AS recipient_display_name FROM qsl_platform_invites i LEFT JOIN qsl_platform_users u ON u.id=i.issuer LEFT JOIN qsl_platform_users r ON r.id=i.used_by';
        $s=$pdo->prepare($sql.($root?'':' WHERE i.issuer=? AND i.deleted=0').' ORDER BY i.created_at DESC');$s->execute($root?[]:[$issuer]);$invites=$s->fetchAll();
        foreach($invites as &$invite){$invite['code']=platform_invite_decrypt($invite['code_cipher']);unset($invite['code_cipher']);if($invite['issuer']==='root'){$invite['issuer_name']='系统管理员';$invite['issuer_display_name']=$GLOBALS['platform_root_config']['app']['admin_username']??'';}}unset($invite);
        json_response(['data'=>['is_admin'=>$root,'can_invite'=>$inviteAllowed,'tenant_id'=>$self['id']??null,'users'=>$users,'invites'=>$invites,'features'=>platform_features()]+platform_policy()]);
    }
    if($_SERVER['REQUEST_METHOD']!=='POST')json_response(['error'=>'仅支持 GET 或 POST。'],405);
    $input=read_json();$action=$input['action']??'';
    if($action==='invite') {
        if(!$inviteAllowed)json_response(['error'=>'尚未获系统管理员授予邀请权限。'],403);
        $pdo->beginTransaction();$pdo->exec('INSERT IGNORE INTO qsl_platform_settings (id) VALUES (1)');
        $policy=$pdo->query('SELECT * FROM qsl_platform_settings WHERE id=1 FOR UPDATE')->fetch();
        if(!$policy['invites_enabled'])throw new InvalidArgumentException('邀请码已全局停用。');
        if($self){$s=$pdo->prepare('SELECT status,can_invite FROM qsl_platform_users WHERE id=? FOR UPDATE');$s->execute([$issuer]);$fresh=$s->fetch();if(!$fresh||$fresh['status']!=='active'||!$fresh['can_invite'])throw new InvalidArgumentException('邀请权限已失效。');}
        $s=$pdo->prepare('SELECT COUNT(*) FROM qsl_platform_invites WHERE issuer=? AND created_at>DATE_SUB(UTC_TIMESTAMP(),INTERVAL 1 DAY)');$s->execute([$issuer]);if((int)$s->fetchColumn()>=20)throw new InvalidArgumentException('每日最多创建 20 个邀请码。');
        // The settings row serializes issuance. Never reuse a revoked or consumed code.
        $existing=$pdo->prepare('SELECT 1 FROM qsl_platform_invites WHERE token_hash=?');
        for($attempt=0;$attempt<32;$attempt++){
            $token=bin2hex(random_bytes(4));
            if(ctype_digit($token))continue;
            $existing->execute([hash('sha256',$token)]);
            if(!$existing->fetchColumn())break;
        }
        if($attempt===32)throw new RuntimeException('Invite allocation failed');
        $cipher=platform_invite_encrypt($token);
        $expires=gmdate('Y-m-d H:i:s',time()+(int)$policy['invite_days']*86400);
        $pdo->prepare('INSERT INTO qsl_platform_invites (token_hash,issuer,expires_at,created_at,code_cipher) VALUES (?,?,?,UTC_TIMESTAMP(),?)')->execute([hash('sha256',$token),$issuer,$expires,$cipher]);
        platform_audit($pdo,$issuer,'invite',hash('sha256',$token),['expires_at'=>$expires]);$pdo->commit();
        json_response(['data'=>['code'=>$token,'expires_in_days'=>(int)$policy['invite_days']]],201);
    }
    if(in_array($action,['revoke_invite','delete_invite','ban_invite','unban_invite','invite_expiry'],true)) {
        $hash=$input['token_hash']??'';if(!is_string($hash)||!preg_match('/^[a-f0-9]{64}$/D',$hash))throw new InvalidArgumentException('邀请码编号无效。');
        $pdo->beginTransaction();$s=$pdo->prepare('SELECT * FROM qsl_platform_invites WHERE token_hash=? FOR UPDATE');$s->execute([$hash]);$invite=$s->fetch();
        if(!$invite||(!$root&&($invite['issuer']!==$issuer||$invite['deleted']))) { $pdo->rollBack();json_response(['error'=>'无权操作此邀请码。'],403); }
        if(!$root&&!in_array($action,['revoke_invite','delete_invite'],true)){$pdo->rollBack();json_response(['error'=>'仅系统管理员可操作。'],403);}
        if($action==='invite_expiry'){
            $value=$input['expires_at']??null;$date=is_string($value)?DateTimeImmutable::createFromFormat('!Y-m-d\TH:i',$value,new DateTimeZone('UTC')):false;
            if(!$date||$date->format('Y-m-d\TH:i')!==$value||$date->getTimestamp()<=time()||$invite['used_by']||$invite['deleted'])throw new InvalidArgumentException('请填写未来的 UTC 时间，已使用或已删除的邀请码不能延期。');
            $pdo->prepare('UPDATE qsl_platform_invites SET expires_at=? WHERE token_hash=?')->execute([$date->format('Y-m-d H:i:s'),$hash]);
        }else{
            $updates=['revoke_invite'=>'revoked=1','delete_invite'=>'deleted=1,revoked=1','ban_invite'=>'banned=1','unban_invite'=>'banned=0'];
            $pdo->prepare('UPDATE qsl_platform_invites SET '.$updates[$action].' WHERE token_hash=?')->execute([$hash]);
        }
        platform_audit($pdo,$issuer,$action,$hash,$action==='invite_expiry'?['expires_at'=>$date->format('Y-m-d H:i:s')]:[]);
        $pdo->commit();json_response(['data'=>['ok'=>true]]);
    }
    platform_root_only();
    if($action==='invite_policy'){
        $days=filter_var($input['days']??null,FILTER_VALIDATE_INT);
        if(!is_bool($input['enabled']??null)||$days===false||$days<1||$days>3650)throw new InvalidArgumentException('有效期须为 1–3650 天。');
        $pdo->beginTransaction();
        $pdo->prepare('INSERT INTO qsl_platform_settings (id,invites_enabled,invite_days) VALUES (1,?,?) ON DUPLICATE KEY UPDATE invites_enabled=VALUES(invites_enabled),invite_days=VALUES(invite_days)')->execute([(int)$input['enabled'],$days]);
        platform_audit($pdo,$issuer,$action,'platform',['enabled'=>$input['enabled'],'days'=>$days]);$pdo->commit();
    }elseif($action==='registration'){
        if(!is_bool($input['enabled']??null))throw new InvalidArgumentException('开关格式不正确。');
        $pdo->beginTransaction();
        $pdo->prepare('INSERT INTO qsl_platform_settings (id,registration_open) VALUES (1,?) ON DUPLICATE KEY UPDATE registration_open=VALUES(registration_open)')->execute([(int)$input['enabled']]);
        platform_audit($pdo,$issuer,$action,'platform',['enabled'=>$input['enabled']]);$pdo->commit();
    }elseif($action==='create'){json_response(['data'=>platform_registration($input,true)],201);
    }elseif($action==='approve'){platform_provision((string)($input['id']??''));
    }elseif(in_array($action,['disable','enable','grant_invite','ban','delete_user','permissions'],true)){
        $id=$input['id']??'';if(!is_string($id)||!preg_match('/^[a-f0-9]{32}$/D',$id))throw new InvalidArgumentException('账号编号无效。');
        $pdo->beginTransaction();$s=$pdo->prepare('SELECT * FROM qsl_platform_users WHERE id=? FOR UPDATE');$s->execute([$id]);$user=$s->fetch();
        if(!$user||$user['status']==='deleted')throw new InvalidArgumentException('账号不存在或已删除。');
        $auditDetails=[];
        if($action==='permissions'){
            $permissions=$input['permissions']??null;if(!is_array($permissions)||array_diff(array_keys($permissions),array_keys(platform_features())))throw new InvalidArgumentException('权限格式无效。');
            foreach($permissions as $value)if(!is_bool($value))throw new InvalidArgumentException('权限须为开关值。');
            $pdo->prepare('UPDATE qsl_platform_users SET permissions=? WHERE id=?')->execute([json_encode(array_replace(platform_permissions($user),$permissions)),$id]);
            $auditDetails=['permissions'=>array_replace(platform_permissions($user),$permissions)];
        }elseif($action==='grant_invite'){
            if(!is_bool($input['enabled']??null))throw new InvalidArgumentException('权限格式不正确。');
            $pdo->prepare('UPDATE qsl_platform_users SET can_invite=? WHERE id=?')->execute([(int)$input['enabled'],$id]);
            if(!$input['enabled'])$pdo->prepare('UPDATE qsl_platform_invites SET revoked=1 WHERE issuer=? AND used_by IS NULL')->execute([$id]);
            $auditDetails=['enabled'=>$input['enabled']];
        }else{
            if($action==='delete_user'&&($input['confirm_username']??null)!==$user['username'])throw new InvalidArgumentException('请输入账号名称确认删除。');
            $until=null;
            if($action==='ban'&&($input['until']??'')!==''){
                $value=$input['until'];$date=is_string($value)?DateTimeImmutable::createFromFormat('!Y-m-d\TH:i',$value,new DateTimeZone('UTC')):false;
                if(!$date||$date->format('Y-m-d\TH:i')!==$value||$date->getTimestamp()<=time()||!$user['database_name'])throw new InvalidArgumentException('临时封禁须填写未来 UTC 时间，且账号已开通。');$until=$date->format('Y-m-d H:i:s');
            }
            if($action==='enable'&&!$user['database_name'])throw new InvalidArgumentException('请先审核开通账号。');
            platform_clear_sessions($user);
            $state=$action==='enable'?'active':($action==='delete_user'?'deleted':'banned');
            $pdo->prepare('UPDATE qsl_platform_users SET status=?,ban_until=? WHERE id=?')->execute([$state,$until,$id]);
            if($state!=='active')$pdo->prepare('UPDATE qsl_platform_invites SET revoked=1 WHERE issuer=? AND used_by IS NULL')->execute([$id]);
            $auditDetails=['status'=>$state,'until'=>$until];
        }
        platform_audit($pdo,$issuer,$action,$id,$auditDetails);
        $pdo->commit();
    }else throw new InvalidArgumentException('不支持的操作。');
    json_response(['data'=>['ok'=>true]]);
}catch(InvalidArgumentException $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();json_response(['error'=>$e->getMessage()],422);}
catch(Throwable $e){if(isset($pdo)&&$pdo->inTransaction())$pdo->rollBack();error_log('Platform failure: '.get_class($e));json_response(['error'=>'平台操作未完成，请检查数据库和私有配置目录权限。'],503);}
