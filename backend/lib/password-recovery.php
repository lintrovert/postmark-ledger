<?php
declare(strict_types=1);
require_once __DIR__ . '/credential-vault.php';
require_once __DIR__.'/site-url.php';
require_once __DIR__ . '/security-events.php';
require_once __DIR__ . '/recovery-directory.php';

function recovery_table(string $database, string $table): string
{
    return member_qualified_table($database,$table);
}

function recovery_root_table(string $table): string
{
    return recovery_table($GLOBALS['platform_root_config']['db']['database'], $table);
}

function recovery_target(PDO $pdo, string $identifier, bool $byOwner = false, bool $includeBanned = false): ?array
{
    $root = $GLOBALS['platform_root_config'];
    $app = $root['app']; $database = $root['db']['database']; $owner = 'root';
    if (($byOwner && $identifier !== 'root') || (!$byOwner && $identifier !== ($app['admin_username'] ?? ''))) {
        $stmt = $pdo->prepare('SELECT * FROM ' . recovery_root_table('qsl_platform_users') . ' WHERE ' . ($byOwner ? 'id' : 'username') . '=? FOR UPDATE');
        $stmt->execute([$identifier]); $user = $stmt->fetch(PDO::FETCH_ASSOC);
        if (!$user || (!$byOwner && !hash_equals($user['username'], $identifier))) return null;
        $expiredBan = $user['status'] === 'banned' && $user['ban_until'] && strtotime($user['ban_until'] . ' UTC') <= time();
        if ($user['status'] !== 'active' && !$expiredBan && !($includeBanned && $user['status']==='banned')) return null;
        if (!member_storage_matches($user['id'], $user['database_name'])) return null;
        $owner = $user['id']; $database = $user['database_name'];
        $app = ['admin_username' => $user['username'], 'admin_password_hash' => $user['password_hash'], 'auth_version' => $user['install_version']];
    }
    if (empty($app['admin_password_hash']) || empty($app['auth_version'])) return null;
    $stmt = $pdo->prepare('SELECT * FROM ' . recovery_table($database, 'qsl_admin_accounts') . ' WHERE install_version=? FOR UPDATE');
    $stmt->execute([$app['auth_version']]); $account = $stmt->fetch(PDO::FETCH_ASSOC);
    if (!$account || !filter_var($account['email'], FILTER_VALIDATE_EMAIL)) return null;
    $stmt = $pdo->prepare('SELECT verified_email_hash,verified_at FROM ' . recovery_table($database, 'admin_email_verifications') . ' WHERE install_version=?');
    $stmt->execute([$account['install_version']]); $verification = $stmt->fetch(PDO::FETCH_ASSOC);
    if (!$verification || !$verification['verified_at'] || !hash_equals($verification['verified_email_hash'] ?? '', hash('sha256', $account['email']))) return null;
    return $account + ['owner' => $owner, 'database' => $database, 'username' => $app['admin_username']];
}

function recovery_client_limit(PDO $pdo): int
{
    $key = hash_hmac('sha256', 'password-recovery:' . ($_SERVER['REMOTE_ADDR'] ?? ''), vault_runtime_key());
    $table = recovery_root_table('qsl_recovery_limits'); $now = time();
    $pdo->beginTransaction();
    $pdo->prepare('INSERT IGNORE INTO ' . $table . ' (client_hash,window_start,attempts) VALUES (?,?,0)')->execute([$key,$now]);
    $stmt=$pdo->prepare('SELECT * FROM ' . $table . ' WHERE client_hash=? FOR UPDATE');$stmt->execute([$key]);$row=$stmt->fetch(PDO::FETCH_ASSOC);
    $start=(int)$row['window_start'];$attempts=(int)$row['attempts'];
    if($start+900<=$now){$start=$now;$attempts=0;}
    $retry=$attempts>=20?max(1,$start+900-$now):0;
    if(!$retry)$pdo->prepare('UPDATE ' . $table . ' SET window_start=?,attempts=? WHERE client_hash=?')->execute([$start,$attempts+1,$key]);
    $pdo->commit();return $retry;
}

function recovery_queue(PDO $pdo, array $account, string $kind, ?string $tokenHash, string $subject, string $body, int $expiry): void
{
    $context='recovery-mail:'.$account['owner'].':'.$kind.':'.$account['install_version'];
    $envelope=vault_seal($context,['to'=>$account['email'],'subject'=>$subject,'body'=>$body]);
    $pdo->prepare('INSERT INTO '.recovery_root_table('qsl_recovery_mail').' (owner,kind,install_version,auth_version,email_hash,token_hash,envelope,expires_at,next_attempt,attempts) VALUES (?,?,?,?,?,?,?,?,?,0)
        ON DUPLICATE KEY UPDATE install_version=VALUES(install_version),auth_version=VALUES(auth_version),email_hash=VALUES(email_hash),token_hash=VALUES(token_hash),envelope=VALUES(envelope),expires_at=VALUES(expires_at),next_attempt=VALUES(next_attempt),attempts=0')
        ->execute([$account['owner'],$kind,$account['install_version'],$account['auth_version'],hash('sha256',$account['email']),$tokenHash,$envelope,$expiry,time()]);
}

function recovery_request(PDO $pdo, string $identifier, ?string $email=null): void
{
    if(str_contains($identifier,'@'))recovery_directory_ensure($pdo);
    $pdo->beginTransaction();
    $account=recovery_resolve($pdo,$identifier);
    if(!$account||($email!==null&&!hash_equals($account['email'],$email))||empty($GLOBALS['platform_root_config']['mail']['enabled'])){$pdo->commit();return;}
    $email=$account['email'];
    $table=recovery_root_table('qsl_password_resets');
    $stmt=$pdo->prepare('SELECT * FROM '.$table.' WHERE owner=? FOR UPDATE');$stmt->execute([$account['owner']]);$row=$stmt->fetch(PDO::FETCH_ASSOC)?:[];
    $now=time();$window=(int)($row['window_start']??0);$requests=(int)($row['requests']??0);
    if($window+3600<=$now){$window=$now;$requests=0;}
    if((int)($row['requested_at']??0)+60>$now||$requests>=5){$pdo->commit();return;}
    $code=strtoupper(bin2hex(random_bytes(16)));$hash=hash('sha256',$code);
    $pdo->prepare('INSERT INTO '.$table.' (owner,install_version,auth_version,email_hash,token_hash,expires_at,failures,requested_at,window_start,requests) VALUES (?,?,?,?,?,?,0,?,?,?)
        ON DUPLICATE KEY UPDATE install_version=VALUES(install_version),auth_version=VALUES(auth_version),email_hash=VALUES(email_hash),token_hash=VALUES(token_hash),expires_at=VALUES(expires_at),failures=0,requested_at=VALUES(requested_at),window_start=VALUES(window_start),requests=VALUES(requests)')
        ->execute([$account['owner'],$account['install_version'],$account['auth_version'],hash('sha256',$email),$hash,$now+900,$now,$window,$requests+1]);
    $link=website_mail_link('password-reset',['token'=>$code,'account'=>$account['username']]);
    $body="请打开以下链接设置新密码。链接在 15 分钟内有效，仅可使用一次。\n\n".$link."\n\n如果并非本人申请，可忽略此邮件。";
    recovery_queue($pdo,$account,'reset',$hash,($GLOBALS['platform_root_config']['app']['site_name']??'求戳信管理系统').' - 密码找回',$body,$now+900);
    record_security_event($pdo,$account['install_version'],'password_reset_requested',0,$account['database']);
    $pdo->commit();
}

function recovery_confirm(PDO $pdo, string $identifier, ?string $email, string $code, string $password): bool
{
    if(str_contains($identifier,'@'))recovery_directory_ensure($pdo);
    $pdo->beginTransaction();$account=recovery_resolve($pdo,$identifier);
    if(!$account||($email!==null&&!hash_equals($account['email'],$email))){$pdo->commit();return false;}
    $email=$account['email'];
    $table=recovery_root_table('qsl_password_resets');
    $stmt=$pdo->prepare('SELECT * FROM '.$table.' WHERE owner=? FOR UPDATE');$stmt->execute([$account['owner']]);$row=$stmt->fetch(PDO::FETCH_ASSOC);
    $active=$row&&!empty($row['token_hash'])&&(int)$row['expires_at']>time()&&$row['install_version']===$account['install_version']&&$row['auth_version']===$account['auth_version']&&hash_equals($row['email_hash'],hash('sha256',$email));
    if(!$active||!hash_equals($row['token_hash'],hash('sha256',$code))){
        if($active){
            $failures=(int)$row['failures']+1;
            $pdo->prepare('UPDATE '.$table.' SET failures=?,token_hash=? WHERE owner=?')->execute([$failures,$failures>=5?null:$row['token_hash'],$account['owner']]);
            if($failures>=5)$pdo->prepare('DELETE FROM '.recovery_root_table('qsl_recovery_mail')." WHERE owner=? AND kind='reset'")->execute([$account['owner']]);
        }
        $pdo->commit();return false;
    }
    if(password_verify($password,$account['password_hash']))throw new InvalidArgumentException('新密码不能与当前密码相同。');
    $newVersion=bin2hex(random_bytes(32));
    $pdo->prepare('UPDATE '.recovery_table($account['database'],'qsl_admin_accounts').' SET password_hash=?,auth_version=? WHERE install_version=?')->execute([password_hash($password,PASSWORD_DEFAULT),$newVersion,$account['install_version']]);
    $pdo->prepare('DELETE FROM '.recovery_table($account['database'],'admin_sessions').' WHERE auth_version=?')->execute([$account['auth_version']]);
    $pdo->prepare('DELETE FROM '.recovery_table($account['database'],'admin_login_attempts').' WHERE client_hash IN (?,?)')
        ->execute([hash('sha256',($_SERVER['REMOTE_ADDR']??'').$account['install_version']),hash('sha256','account-change:'.$account['install_version'])]);
    $pdo->prepare('UPDATE '.recovery_table($account['database'],'admin_email_verifications').' SET challenge_hash=NULL,challenge_email_hash=NULL,challenge_auth_version=NULL,expires_at=0,failures=0 WHERE install_version=?')->execute([$account['install_version']]);
    recovery_invalidate($pdo,$account['owner']);
    $account['auth_version']=$newVersion;
    recovery_queue($pdo,$account,'notice',null,($GLOBALS['platform_root_config']['app']['site_name']??'求戳信管理系统').' - 登录密码已重置','账号：'.$account['username']."\n\n你的登录密码已通过邮箱重置，所有旧会话均已退出。请使用新密码重新登录。\n如非本人操作，请立即联系系统管理员，并检查邮箱安全。",time()+86400);
    record_security_event($pdo,$account['install_version'],'password_reset_completed',0,$account['database']);
    $pdo->commit();return true;
}

function recovery_invalidate(PDO $pdo, string $owner): void
{
    if(!$pdo->inTransaction())throw new LogicException('Transaction required');
    $pdo->prepare('UPDATE '.recovery_root_table('qsl_password_resets').' SET token_hash=NULL,expires_at=0,failures=0 WHERE owner=?')->execute([$owner]);
    $pdo->prepare('DELETE FROM '.recovery_root_table('qsl_recovery_mail').' WHERE owner=?')->execute([$owner]);
}

function recovery_run_mail(PDO $pdo, callable $deliver, int $limit=20): array
{
    $limit=max(1,min(100,$limit));$lock='qsl-recovery-'.substr(hash('sha256',$GLOBALS['platform_root_config']['db']['database']),0,40);
    $stmt=$pdo->prepare('SELECT GET_LOCK(?,0)');$stmt->execute([$lock]);
    if((int)$stmt->fetchColumn()!==1)return ['sent'=>0,'failed'=>0,'discarded'=>0,'busy'=>true];
    $report=['sent'=>0,'failed'=>0,'discarded'=>0,'busy'=>false];$table=recovery_root_table('qsl_recovery_mail');
    try {
        $pdo->prepare('DELETE FROM '.$table.' WHERE expires_at<=?')->execute([time()]);
        $pdo->prepare('UPDATE '.recovery_root_table('qsl_password_resets').' SET token_hash=NULL,expires_at=0,failures=0 WHERE expires_at<=? AND token_hash IS NOT NULL')->execute([time()]);
        $pdo->prepare('DELETE FROM '.recovery_root_table('qsl_recovery_limits').' WHERE window_start<?')->execute([time()-86400]);
        $stmt=$pdo->prepare('SELECT * FROM '.$table.' WHERE next_attempt<=? ORDER BY next_attempt,owner LIMIT '.$limit);$stmt->execute([time()]);
        foreach($stmt->fetchAll(PDO::FETCH_ASSOC) as $row){
            try {
                $pdo->beginTransaction();$account=recovery_target($pdo,$row['owner'],true);
                $valid=$account&&$account['install_version']===$row['install_version']&&$account['auth_version']===$row['auth_version']&&hash_equals(hash('sha256',$account['email']),$row['email_hash']);
                if($valid&&$row['kind']==='reset'){
                    $check=$pdo->prepare('SELECT token_hash,expires_at FROM '.recovery_root_table('qsl_password_resets').' WHERE owner=? FOR UPDATE');$check->execute([$row['owner']]);$reset=$check->fetch(PDO::FETCH_ASSOC);
                    $valid=$reset&&$reset['token_hash']!==null&&hash_equals($reset['token_hash'],$row['token_hash'])&&(int)$reset['expires_at']>time();
                }
                $pdo->commit();
                if(!$valid){$pdo->prepare('DELETE FROM '.$table.' WHERE owner=? AND kind=? AND envelope=?')->execute([$row['owner'],$row['kind'],$row['envelope']]);$report['discarded']++;continue;}
                $data=vault_open('recovery-mail:'.$row['owner'].':'.$row['kind'].':'.$row['install_version'],$row['envelope']);
                if(!is_string($data['to']??null)||!hash_equals($account['email'],$data['to'])||!is_string($data['subject']??null)||!is_string($data['body']??null))throw new RuntimeException('RECOVERY_MAIL_INVALID');
                $deliver($data['to'],$data['subject'],$data['body']);
                $pdo->prepare('DELETE FROM '.$table.' WHERE owner=? AND kind=? AND envelope=?')->execute([$row['owner'],$row['kind'],$row['envelope']]);$report['sent']++;
            } catch(Throwable $error){
                if($pdo->inTransaction())$pdo->rollBack();
                $attempts=(int)$row['attempts']+1;
                if($attempts>=3)$pdo->prepare('DELETE FROM '.$table.' WHERE owner=? AND kind=? AND envelope=?')->execute([$row['owner'],$row['kind'],$row['envelope']]);
                else $pdo->prepare('UPDATE '.$table.' SET attempts=?,next_attempt=? WHERE owner=? AND kind=? AND envelope=?')->execute([$attempts,time()+($attempts===1?60:300),$row['owner'],$row['kind'],$row['envelope']]);
                error_log('Recovery mail attempt failed: '.get_class($error));$report['failed']++;
            }
        }
        return $report;
    } finally {$stmt=$pdo->prepare('SELECT RELEASE_LOCK(?)');$stmt->execute([$lock]);}
}
