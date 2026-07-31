<?php
declare(strict_types=1);
require_once __DIR__.'/platform-audit.php';

require_once __DIR__.'/member-storage.php';
require_once __DIR__.'/demo-access.php';
function platform_db(): PDO {
    static $pdo;
    if ($pdo) return $pdo;
    $db = $GLOBALS['platform_root_config']['db'];
    $pdo = new PDO(sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4', $db['host'],$db['port'],$db['database']),$db['username'],$db['password'],[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC,PDO::ATTR_EMULATE_PREPARES=>false]);
    qsl_schema_cached($pdo, dirname(__DIR__,2), $db);
    return $pdo;
}
function platform_user(string $id): ?array {
    $s=platform_db()->prepare('SELECT * FROM qsl_platform_users WHERE id=?'); $s->execute([$id]); return $s->fetch() ?: null;
}
function platform_policy(): array {
    $row=platform_db()->query('SELECT registration_open,invites_enabled,invite_days FROM qsl_platform_settings WHERE id=1')->fetch();
    return $row ?: ['registration_open'=>0,'invites_enabled'=>1,'invite_days'=>7];
}
function platform_features(): array {return ['cards'=>'求戳信与明信片','gallery'=>'图片图库','notifications'=>'邮件通知','address'=>'回邮地址','manage_records'=>'录入及编辑','remove_records'=>'删除记录','receive_units'=>'逐件核收','send_parcels'=>'登记寄出','print_labels'=>'寄送打印','export_records'=>'导出记录'];}
function platform_permissions(array $user): array {
    $stored=json_decode($user['permissions']??'null',true);
    return array_replace(array_fill_keys(array_keys(platform_features()),true),is_array($stored)?$stored:[]);
}
function platform_clear_sessions(array $user): void {
    if (!$user['database_name']) return;
    if (!member_storage_matches($user['id'],$user['database_name'])) throw new RuntimeException('Invalid schema');
    $db=$GLOBALS['platform_root_config']['db'];
    $pdo=member_connection($db,$user['database_name']);
    $pdo->exec('DELETE FROM admin_sessions');
}
function platform_invite_key(): string {
    static $key;
    if ($key) return $key;
    $dir=__DIR__.'/../tenant-config';
    if (!is_dir($dir) && !mkdir($dir,0700,true)) throw new RuntimeException('Cannot create private key directory');
    $path=$dir.'/.invite-key.php'; $file=fopen($path,'c+');
    if (!$file || !flock($file,LOCK_EX)) throw new RuntimeException('Cannot access invitation key');
    try {
        if (fstat($file)['size']===0) {
            $encoded=base64_encode(random_bytes(32));
            $content='<?php return '.var_export($encoded,true).';';
            if (fwrite($file,$content)!==strlen($content)) throw new RuntimeException('Cannot save invitation key');
            fflush($file); @chmod($path,0600);
        }
        flock($file,LOCK_UN);
        $key=base64_decode(require $path,true);
        if (!is_string($key)||strlen($key)!==32) throw new RuntimeException('Invalid invitation key');
        return $key;
    } finally {flock($file,LOCK_UN);fclose($file);}
}
function platform_invite_encrypt(string $code): string {
    $iv=random_bytes(12);$tag='';$encrypted=openssl_encrypt($code,'aes-256-gcm',platform_invite_key(),OPENSSL_RAW_DATA,$iv,$tag,'qsl-invitation');
    if ($encrypted===false) throw new RuntimeException('Cannot encrypt invite');
    return base64_encode($iv.$tag.$encrypted);
}
function platform_invite_decrypt(?string $cipher): ?string {
    if (!$cipher) return null;
    $raw=base64_decode($cipher,true);if($raw===false||strlen($raw)<29)return null;
    $value=openssl_decrypt(substr($raw,28),'aes-256-gcm',platform_invite_key(),OPENSSL_RAW_DATA,substr($raw,0,12),substr($raw,12,16),'qsl-invitation');
    return $value===false?null:$value;
}
function platform_context(): void {
    $GLOBALS['platform_root_config']=$GLOBALS['config'];
    if(defined('QSL_RECOVERY_CONTEXT')&&QSL_RECOVERY_CONTEXT)return;
    $token=admin_request_token(); $id='';
    if (preg_match('/^([a-f0-9]{32})\.([a-f0-9]{64})$/D',$token,$m)) {
        $id=$m[1]; $_SERVER['HTTP_X_ADMIN_TOKEN']=$m[2];
        if (isset($_SERVER['HTTP_AUTHORIZATION'])) $_SERVER['HTTP_AUTHORIZATION']='Bearer '.$m[2];
    } elseif ($token === '' && isset($_GET['tenant'])) {
        if (!is_string($_GET['tenant']) || !preg_match('/^[a-f0-9]{32}$/D',$_GET['tenant'])) json_response(['error'=>'无效的台站入口。'],404);
        $id=$_GET['tenant'];
    }
    // Use the resolved handler, not the public URL (which has no PHP suffix).
    $endpoint=basename($_SERVER['SCRIPT_FILENAME']??$_SERVER['SCRIPT_NAME']??'');
    if ($endpoint === 'auth.php' && !isset($_GET['action'])) {
        $input=read_json();
        if (is_string($input['username'] ?? null)) {
            $s=platform_db()->prepare('SELECT id FROM qsl_platform_users WHERE username=?');$s->execute([trim($input['username'])]);$id=$s->fetchColumn() ?: '';
        }
    }
    if ($id === '') return;
    $user=platform_user($id);
    if ($user && $user['status']==='banned' && $user['ban_until'] && strtotime($user['ban_until'].' UTC')<=time()) {
        platform_clear_sessions($user);
        $pdo=platform_db();$pdo->beginTransaction();
        try {
            $update=$pdo->prepare("UPDATE qsl_platform_users SET status='active',ban_until=NULL WHERE id=? AND status='banned' AND ban_until<=UTC_TIMESTAMP()");$update->execute([$id]);
            if($update->rowCount()===1)platform_audit($pdo,'system','ban_expired',$id,['status'=>'active']);
            $pdo->commit();
        } catch(Throwable $error){if($pdo->inTransaction())$pdo->rollBack();throw $error;}
        $user=platform_user($id);
    }
    if (!$user || $user['status']!=='active' || !$user['database_name']) json_response(['error'=>'账号尚未启用或已停用。'],403);
    if (!member_storage_matches($user['id'],$user['database_name'])) throw new RuntimeException('Invalid tenant schema');
    $GLOBALS['platform_tenant']=$user;
    if (postmark_demo_user($user) && !postmark_demo_allows($endpoint,$_SERVER['REQUEST_METHOD']??'GET')) {
        json_response(['error'=>'演示账号仅可浏览演示数据。'],403);
    }
    $features=['letters.php'=>'cards','letter-public.php'=>'cards','letter-receive.php'=>'cards','letter-images.php'=>'gallery','letter-mail.php'=>'notifications','letter-mail-settings.php'=>'notifications','settings.php'=>'address','mail-test.php'=>'notifications'];
    $permissions=platform_permissions($user);
    $method=$_SERVER['REQUEST_METHOD']??'GET';
    $actionPermission=match($endpoint){
        'letters.php'=>match($method){'POST','PUT'=>'manage_records','DELETE'=>'remove_records',default=>match($_GET['view']??''){'export'=>'export_records','print'=>'print_labels',default=>null}},
        'letter-images.php'=>match($method){'POST'=>'manage_records','DELETE'=>'remove_records',default=>null},
        'unit-delete.php'=>'remove_records',
        'letter-print-mark.php','letter-units-print.php','return-print.php'=>'print_labels',
        'letter-receive.php','unit-receive.php','unit-events.php'=>$method==='GET'?null:'receive_units',
        'letter-pool.php'=>$method==='PUT'?'manage_records':null,
        'dispatch.php'=>match($method){'POST'=>'manage_records','PUT'=>(read_json()['action']??'')==='cancel'?'remove_records':'send_parcels',default=>null},
        default=>null
    };
    if (in_array($endpoint,['letter-units-print.php','return-print.php'],true) && isset($_GET['export']) && !$permissions['export_records']) json_response(['error'=>'没有导出权限。'],403);
    if ($actionPermission && !$permissions[$actionPermission]) json_response(['error'=>'此账号没有所需操作权限。'],403);
    if (isset($features[$endpoint]) && !$permissions[$features[$endpoint]]) json_response(['error'=>'系统管理员已关闭此账号的该项功能。'],403);
    if ($endpoint==='account.php' && ($_SERVER['REQUEST_METHOD']??'GET')==='PUT' && !$permissions['address']) json_response(['error'=>'回邮地址设置权限已关闭。'],403);
    $config=&$GLOBALS['config'];
    $config['db']['database']=$user['database_name'];
    $config['app']['admin_username']=$user['username']; $config['app']['admin_password_hash']=$user['password_hash'];
    $config['app']['admin_email']=$user['email']; $config['app']['auth_version']=$user['install_version'];
    $config['app']['admin_token']=''; $config['app']['site_name']=$user['username'].' 求戳信';
    $config['notifications']=['enabled'=>false];
}
function platform_root_only(): void {
    require_admin();
    if (!empty($GLOBALS['platform_tenant'])) json_response(['error'=>'仅系统管理员可操作。'],403);
}
function platform_provision(string $id, string $actor = 'root'): void {
    if (!preg_match('/^[a-f0-9]{32}$/D',$id)) throw new InvalidArgumentException('账号编号无效。');
    $pdo=platform_db(); $lock='qsl-provision-'.$id;
    $s=$pdo->prepare('SELECT GET_LOCK(?,10)');$s->execute([$lock]);
    if ((int)$s->fetchColumn()!==1) throw new RuntimeException('Provision busy');
    try {
        $user=platform_user($id);
        if (!$user || !in_array($user['status'],['pending','provisioning'],true)) throw new InvalidArgumentException('账号状态不允许开通。');
        $name='member_'.$id;
        $pdo->prepare("UPDATE qsl_platform_users SET status='provisioning' WHERE id=? AND status IN ('pending','provisioning')")->execute([$id]);
        if (platform_user($id)['status']!=='provisioning') throw new RuntimeException('Provisioning cancelled');
        $db=$GLOBALS['platform_root_config']['db'];
        $business=member_connection($db,$name);
        ensure_qsl_schema($business,dirname(__DIR__,2));
        $pdo->beginTransaction();
        $s=$pdo->prepare("UPDATE qsl_platform_users SET status='active',database_name=?,approved_at=UTC_TIMESTAMP() WHERE id=? AND status='provisioning'");$s->execute([$name,$id]);
        if ($s->rowCount()!==1) throw new RuntimeException('Provisioning cancelled');
        platform_audit($pdo,$actor,'approve',$id,['status'=>'active']);
        $pdo->commit();
    } catch(Throwable $error){if($pdo->inTransaction())$pdo->rollBack();throw $error;}
    finally {$s=$pdo->prepare('SELECT RELEASE_LOCK(?)');$s->execute([$lock]);}
}
function platform_registration(array $input, bool $admin = false): array {
    $username=$input['username']??null;$password=$input['password']??null;$email=$input['email']??'';$invite=$input['invite']??'';
    if (!is_string($username)||!preg_match('/^[A-Za-z0-9][A-Za-z0-9_.-]{2,63}$/D',$username)) throw new InvalidArgumentException('账号须为 3–64 位字母、数字、点、下划线或短横线。');
    if (postmark_demo_user(['username'=>$username]) || strcasecmp($username,$GLOBALS['platform_root_config']['app']['admin_username']??'admin')===0) throw new InvalidArgumentException('账号不可用。');
    if (!qsl_password_valid($password)) throw new InvalidArgumentException(QSL_PASSWORD_RULE);
    if (!is_string($email)||strlen($email)>254||($email!==''&&!filter_var($email,FILTER_VALIDATE_EMAIL))) throw new InvalidArgumentException('邮箱格式不正确。');
    if (!is_string($invite)||strlen($invite)>128) throw new InvalidArgumentException('邀请码格式不正确。');
    $displayName=$input['display_name']??$username;
    if(!is_string($displayName)||trim($displayName)===''||mb_strlen($displayName)>32)throw new InvalidArgumentException('请填写 1–32 字的显示名称。');
    $displayName=trim($displayName);
    $pdo=platform_db();$id=bin2hex(random_bytes(16));$auto=$admin;
    $pdo->beginTransaction();
    try {
        if (!$admin && $invite!=='') {
            $pdo->exec('INSERT IGNORE INTO qsl_platform_settings (id) VALUES (1)');
            $policy=$pdo->query('SELECT invites_enabled FROM qsl_platform_settings WHERE id=1 FOR UPDATE')->fetch();
            if (!$policy['invites_enabled']) throw new InvalidArgumentException('邀请码注册已被系统管理员暂停。');
            $hash=hash('sha256',$invite);$s=$pdo->prepare('SELECT * FROM qsl_platform_invites WHERE token_hash=? FOR UPDATE');$s->execute([$hash]);$row=$s->fetch();
            if (!$row||$row['used_by']||$row['revoked']||$row['banned']||$row['deleted']||(strtotime($row['expires_at'].' UTC')<=time())) throw new InvalidArgumentException('邀请码无效、已使用、已停用或已过期。');
            if ($row['issuer']!=='root') {
                $s=$pdo->prepare('SELECT status,can_invite FROM qsl_platform_users WHERE id=? FOR UPDATE');$s->execute([$row['issuer']]);$issuer=$s->fetch();
                if (!$issuer||$issuer['status']!=='active'||!$issuer['can_invite']) throw new InvalidArgumentException('邀请人权限已失效。');
            }
            $auto=true;
            $pdo->prepare('UPDATE qsl_platform_invites SET used_by=? WHERE token_hash=?')->execute([$id,$hash]);
            platform_audit($pdo,$id,'use_invite',$hash);
        } elseif (!$admin && !(bool)$pdo->query('SELECT registration_open FROM qsl_platform_settings WHERE id=1')->fetchColumn()) throw new InvalidArgumentException('公开注册未开放，请使用邀请码。');
        $pdo->prepare('INSERT INTO qsl_platform_users (id,username,password_hash,email,display_name,install_version,created_at) VALUES (?,?,?,?,?,?,UTC_TIMESTAMP())')->execute([$id,$username,password_hash($password,PASSWORD_DEFAULT),$email,$displayName,bin2hex(random_bytes(32))]);
        platform_audit($pdo,$admin?'root':$id,$admin?'create':'register',$id,['method'=>$admin?'admin':($invite!==''?'invite':'public'),'status'=>'pending']);
        $pdo->commit();
    } catch (Throwable $error) {if($pdo->inTransaction())$pdo->rollBack();if($error instanceof PDOException && $error->getCode()==='23000')throw new InvalidArgumentException('账号不可用。');throw $error;}
    if ($auto) platform_provision($id,$admin?'root':'system');
    return ['id'=>$id,'status'=>$auto?'active':'pending'];
}
