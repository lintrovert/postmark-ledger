<?php
declare(strict_types=1);
require_once __DIR__ . '/mail-content.php';
require_once __DIR__ . '/../vendor/phpmailer/src/Exception.php';
require_once __DIR__ . '/../vendor/phpmailer/src/PHPMailer.php';
require_once __DIR__ . '/../vendor/phpmailer/src/SMTP.php';

function create_mailer(array $config): \PHPMailer\PHPMailer\PHPMailer
{
    if (empty($config['enabled'])) { throw new RuntimeException('邮件功能未启用。'); }
    $mail = new \PHPMailer\PHPMailer\PHPMailer(true);
    $mail->CharSet = 'UTF-8';
    $mail->Encoding = 'base64';
    $mail->SMTPDebug = 0;
    $mail->Timeout = (int) ($config['timeout'] ?? 15);
    $mail->getSMTPInstance()->Timelimit = $mail->Timeout;
    if (($config['transport'] ?? 'smtp') === 'smtp') {
        $mail->isSMTP();
        $mail->Host = $config['host'];
        $mail->Port = (int) $config['port'];
        $mail->SMTPAuth = (bool) $config['auth'];
        $mail->Username = $config['username'];
        $mail->Password = $config['password'];
        $mail->SMTPSecure = $config['encryption'] === 'none' ? '' : $config['encryption'];
        if ($mail->SMTPAuth && $mail->SMTPSecure === '') { throw new RuntimeException('SMTP 身份验证需要加密连接。'); }
        $mail->SMTPAutoTLS = $config['encryption'] !== 'none';
        $mail->SMTPOptions = ['ssl' => ['verify_peer' => true, 'verify_peer_name' => true, 'allow_self_signed' => false]];
    } elseif ($config['transport'] === 'mail') {
        $mail->isMail();
    } else { throw new RuntimeException('不支持的邮件传输方式。'); }
    $mail->setFrom($config['from_address'], $config['from_name']);
    if (!empty($config['reply_to'])) { $mail->addReplyTo($config['reply_to']); }
    return $mail;
}

function send_site_mail(string $recipient, string $subject, string $body): void
{
    $mail = create_mailer(site_mail_config());
    $mail->addAddress($recipient);
    $mail->Subject = $subject;
    $mail->Body = site_mail_body($body);
    $mail->isHTML(false);
    try { $mail->send(); }
    catch (\Throwable $error) {
        // Never expose SMTP server responses, credentials or recipient data.
        throw new RuntimeException('邮件发送失败，请检查服务器、端口、加密方式及授权码。');
    } finally { $mail->smtpClose(); }
}

function site_mail_config(): array {
    $config=app_config();$mail=$config['mail']??[];
    if(empty($mail['reply_to'])||!empty($GLOBALS['platform_tenant'])){
        $email=$config['app']['admin_email']??'';
        if(!empty($config['app']['admin_password_hash'])&&function_exists('admin_account')&&function_exists('db'))$email=admin_account(db(),$config['app'])['email'];
        if(filter_var($email,FILTER_VALIDATE_EMAIL))$mail['reply_to']=$email;
    }
    return $mail;
}
