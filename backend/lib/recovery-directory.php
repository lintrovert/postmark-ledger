<?php
declare(strict_types=1);

function recovery_directory_set(PDO $pdo, string $owner, ?array $account): void
{
    if(!$pdo->inTransaction())throw new LogicException('Transaction required');
    $table=recovery_root_table('qsl_recovery_directory');
    $pdo->prepare('DELETE FROM '.$table.' WHERE owner=?')->execute([$owner]);
    if($account)$pdo->prepare('INSERT INTO '.$table.' (owner,email_hash,install_version) VALUES (?,?,?)')
        ->execute([$owner,hash('sha256',strtolower(trim($account['email']))),$account['install_version']]);
}

function recovery_directory_ensure(PDO $pdo): void
{
    $version=$GLOBALS['platform_root_config']['app']['auth_version']??'legacy';
    $state=recovery_root_table('qsl_recovery_directory_state');
    if($pdo->query('SELECT install_version FROM '.$state.' WHERE id=1')->fetchColumn()===$version)return;
    $lock='qsl-recovery-index-'.substr(hash('sha256',$GLOBALS['platform_root_config']['db']['database']),0,32);
    $stmt=$pdo->prepare('SELECT GET_LOCK(?,10)');$stmt->execute([$lock]);
    if((int)$stmt->fetchColumn()!==1)throw new RuntimeException('RECOVERY_DIRECTORY_BUSY');
    try {
        if($pdo->query('SELECT install_version FROM '.$state.' WHERE id=1')->fetchColumn()===$version)return;
        $owners=['root'];
        $rows=$pdo->query('SELECT id,database_name FROM '.recovery_root_table('qsl_platform_users')." WHERE status IN ('active','banned')")->fetchAll(PDO::FETCH_ASSOC);
        foreach($rows as $row)if(preg_match('/^postmark_u_[a-f0-9]{32}$/D',$row['database_name']??''))$owners[]=$row['id'];
        foreach($owners as $owner){
            $pdo->beginTransaction();
            try {$account=recovery_target($pdo,$owner,true,true);recovery_directory_set($pdo,$owner,$account);$pdo->commit();}
            catch(Throwable $error){if($pdo->inTransaction())$pdo->rollBack();throw $error;}
        }
        $pdo->prepare('INSERT INTO '.$state.' (id,install_version) VALUES (1,?) ON DUPLICATE KEY UPDATE install_version=VALUES(install_version)')->execute([$version]);
    } finally {$stmt=$pdo->prepare('SELECT RELEASE_LOCK(?)');$stmt->execute([$lock]);}
}

function recovery_resolve(PDO $pdo, string $identifier): ?array
{
    if(!str_contains($identifier,'@'))return recovery_target($pdo,$identifier);
    $stmt=$pdo->prepare('SELECT d.owner,d.install_version FROM '.recovery_root_table('qsl_recovery_directory').' d LEFT JOIN '.recovery_root_table('qsl_platform_users')." u ON u.id=d.owner WHERE d.email_hash=? AND ((d.owner='root' AND d.install_version=?) OR (u.install_version=d.install_version AND (u.status='active' OR (u.status='banned' AND u.ban_until<=UTC_TIMESTAMP())))) LIMIT 2");
    $stmt->execute([hash('sha256',strtolower($identifier)),$GLOBALS['platform_root_config']['app']['auth_version']??'']);$rows=$stmt->fetchAll(PDO::FETCH_ASSOC);
    if(count($rows)!==1)return null;
    $account=recovery_target($pdo,$rows[0]['owner'],true);
    if(!$account||$account['install_version']!==$rows[0]['install_version']||strcasecmp($identifier,$account['email'])!==0)return null;
    return $account;
}
