<?php
declare(strict_types=1);
require_once __DIR__ . '/fixture-password.php';

recovery_worker();
function recovery_identifier_code(string $identifier,string $owner): string {
 global $pdo,$root;
 $pdo->exec('DELETE FROM qsl_recovery_limits');$pdo->prepare('UPDATE qsl_password_resets SET requested_at=0,window_start=0,requests=0 WHERE owner=?')->execute([$owner]);
 $result=recovery_http('password-reset.php',['action'=>'request','identifier'=>$identifier]);recovery_check($result[0]===200,'Identifier request rejected');
 $s=$pdo->prepare("SELECT * FROM qsl_recovery_mail WHERE owner=? AND kind='reset'");$s->execute([$owner]);$row=$s->fetch();recovery_check((bool)$row,'Identifier did not resolve account');
 $payload=vault_open('recovery-mail:'.$owner.':reset:'.$row['install_version'],$row['envelope'],null,$root);
 preg_match('/[A-F0-9]{4}(?:-[A-F0-9]{4}){7}/',$payload['body'],$match);return $match[0];
}
$code=recovery_identifier_code('ROOT@EXAMPLE.TEST','root');
recovery_check((int)$pdo->query('SELECT COUNT(*) FROM qsl_recovery_directory')->fetchColumn()===2,'Historical verified addresses not backfilled');
$newRootPassword=fixture_password('reset-root');
$r=recovery_http('password-reset.php',['action'=>'confirm','identifier'=>'root@example.test','code'=>$code,'new_password'=>$newRootPassword,'new_password_confirm'=>$newRootPassword]);
recovery_check($r[0]===200,'Email-only reset failed');$password=$newRootPassword;
$token=recovery_http('auth.php',['username'=>'rootadmin','password'=>$password])[1]['data']['token'];
$code=recovery_identifier_code('member_a',$member);
$newMemberPassword=fixture_password('reset-participant');
$r=recovery_http('password-reset.php',['action'=>'confirm','identifier'=>'member_a','code'=>$code,'new_password'=>$newMemberPassword,'new_password_confirm'=>$newMemberPassword]);
recovery_check($r[0]===200,'Account-only reset failed');
$memberToken=recovery_http('auth.php',['username'=>'member_a','password'=>$newMemberPassword])[1]['data']['token'];
$changed=['action'=>'email','email'=>'root@example.test','current_password'=>$newMemberPassword];
recovery_check(recovery_http('account-security.php',$changed,$memberToken)[0]===200,'Member email update failed');
$db='`'.$memberRow['database_name'].'`';$a=$pdo->query('SELECT * FROM '.$db.'.qsl_admin_accounts')->fetch();$mailCode='ABCD1234ABCD1234';
$pdo->prepare('UPDATE '.$db.'.admin_email_verifications SET challenge_email_hash=?,challenge_auth_version=?,challenge_hash=?,expires_at=?')->execute([hash('sha256','root@example.test'),$a['auth_version'],hash('sha256',$mailCode),time()+600]);
recovery_check(recovery_http('email-verification.php',['action'=>'confirm','code'=>$mailCode],$memberToken)[0]===200,'Verified email directory update failed');
$pdo->exec('DELETE FROM qsl_recovery_mail');$pdo->exec('UPDATE qsl_password_resets SET requested_at=0,window_start=0,requests=0');
$r=recovery_http('password-reset.php',['action'=>'request','identifier'=>'root@example.test']);
recovery_check($r[0]===200&&(int)$pdo->query('SELECT COUNT(*) FROM qsl_recovery_mail')->fetchColumn()===0,'Ambiguous shared email selected arbitrary account');
recovery_identifier_code('rootadmin','root');
$pdo->exec('DELETE FROM qsl_recovery_mail');
$r=recovery_http('password-reset.php',['action'=>'request','identifier'=>'member@example.test']);
recovery_check($r[0]===200&&(int)$pdo->query('SELECT COUNT(*) FROM qsl_recovery_mail')->fetchColumn()===0,'Old email directory survived change');
echo "PASS: email-only and account-only lookup/reset, case-insensitive address, historical verified-email backfill, verified address synchronization, old-email invalidation and ambiguous shared-email refusal.\n";
