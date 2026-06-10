<?php
declare(strict_types=1);

function record_security_event(PDO $pdo, string $owner, string $event, int $count = 0, ?string $database = null): void
{
    if (!$pdo->inTransaction() || !in_array($event, ['login_success','login_failed','login_limited','password_check_failed','password_check_limited','password_changed','email_changed','session_revoked','sessions_revoked','email_verification_requested','email_verified','password_reset_requested','password_reset_completed'], true) || $count < 0 || ($database!==null&&!preg_match('/^[A-Za-z0-9_]{1,64}$/D',$database))) {
        throw new LogicException('Invalid security event');
    }
    $table=$database===null?'admin_security_events':member_qualified_table($database,'admin_security_events');
    $pdo->prepare('INSERT INTO '.$table.' (install_version,event,affected_count,created_at) VALUES (?,?,?,UTC_TIMESTAMP())')->execute([$owner,$event,$count]);
}
