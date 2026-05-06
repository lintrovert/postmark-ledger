<?php
if (!isset($locked, $success, $error, $permissionIssues)) { http_response_code(404); exit; }
function field(string $key, string $default = ''): string {
    $value = $_POST[$key] ?? $default;
    return htmlspecialchars(is_string($value) ? $value : '', ENT_QUOTES, 'UTF-8');
}
?>
<!doctype html><html lang="zh-Hans"><head><script src="/assets/appearance.js"></script><script defer src="/assets/vendor/vue/vue.global.prod.js"></script><script src="/assets/i18n-catalog.js"></script><script src="/assets/i18n.js"></script><script defer src="/assets/site.js"></script><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>系统安装</title><link rel="stylesheet" href="/assets/styles.css"><link rel="stylesheet" href="/assets/modern.css"><link rel="stylesheet" href="/assets/workspace.css" media="screen"></head>
<body><header class="app-header" data-heading="系统安装"></header><main id="installApp" class="layout install-layout">
<section class="settings-surface">
<?php if ($locked): ?>
<h2><?= $success ? '安装完成' : '安装入口已锁定' ?></h2>
<p>重新安装请手动删除 <code>backend/install.lock</code>。重装保留已有业务数据，并重设管理员账号和配置。</p>
<a class="primary-button" href="/login">进入管理员登录</a>
<?php else: ?>
<?php foreach ($permissionIssues as $issue): ?><p role="alert" v-pre class="form-error"><?= htmlspecialchars($issue, ENT_QUOTES, 'UTF-8') ?></p><?php endforeach; ?>
<?php if ($error && !$permissionIssues): ?><p role="alert" v-pre class="form-error"><?= htmlspecialchars($error, ENT_QUOTES, 'UTF-8') ?></p><?php endif; ?>
<form method="post" class="form" autocomplete="off">
<input type="hidden" name="csrf" value="<?= htmlspecialchars($_SESSION['csrf'], ENT_QUOTES, 'UTF-8') ?>">
<h2>本站设置</h2>
<label>本站名称<input name="site_name" value="<?= field('site_name', '求戳信管理系统') ?>" required maxlength="60"></label>
<h2>本站数据库</h2>
<label>主机<input name="db_host" value="<?= field('db_host', '127.0.0.1') ?>" required></label>
<label>端口<input name="db_port" type="number" min="1" max="65535" value="<?= field('db_port', '3306') ?>" required></label>
<label>数据库名称<input name="db_name" value="<?= field('db_name', 'postmark_manager') ?>" required></label>
<label>数据库用户名<input name="db_username" value="<?= field('db_username') ?>" required></label>
<label>数据库密码<input name="db_password" type="password" autocomplete="new-password"></label>
<h2>管理员账号</h2>
<label>账号<input name="admin_username" value="<?= field('admin_username', 'admin') ?>" minlength="3" maxlength="64" required></label>
<label>管理员邮箱（可选）<input name="admin_email" type="email" value="<?= field('admin_email') ?>" autocomplete="email" maxlength="254"></label>
<label>密码（至少 8 位，含大写字母、小写字母、数字、符号中的任意两类）<input name="admin_password" type="password" autocomplete="new-password" minlength="8" maxlength="72" required></label>
<label>确认密码<input name="admin_password_confirm" type="password" autocomplete="new-password" minlength="8" maxlength="72" required></label>
<h2>邮箱发信（可选）</h2>
<label class="checkbox-label"><input v-model="mailEnabled" id="mailEnabled" name="mail_enabled" type="checkbox" <?= isset($_POST['mail_enabled']) ? 'checked' : '' ?>>启用邮件发送</label>
<fieldset  :disabled="!mailEnabled" id="mailFields" class="mail-fields">
<label>发信方式<select v-model="transport" id="mailTransport" name="mail_transport"><option value="smtp" <?= field('mail_transport', 'smtp') === 'smtp' ? 'selected' : '' ?>>SMTP</option><option value="mail" <?= field('mail_transport') === 'mail' ? 'selected' : '' ?>>服务器 PHP mail()</option></select></label>
<label>发件人邮箱<input name="mail_from_address" type="email" value="<?= field('mail_from_address') ?>" maxlength="254"></label>
<label>发件人名称（留空使用本站名称）<input name="mail_from_name" value="<?= field('mail_from_name') ?>" maxlength="120"></label>
<label>回复邮箱（可选）<input name="mail_reply_to" type="email" value="<?= field('mail_reply_to') ?>" maxlength="254"></label>
<fieldset v-show="transport === 'smtp'" :disabled="transport !== 'smtp'" id="smtpFields" class="mail-fields">
<label>SMTP 主机<input name="smtp_host" value="<?= field('smtp_host') ?>" placeholder="smtp.example.com"></label>
<label>端口<input name="smtp_port" type="number" min="1" max="65535" value="<?= field('smtp_port', '587') ?>"></label>
<label>连接加密<select name="smtp_encryption"><option value="tls" <?= field('smtp_encryption', 'tls') === 'tls' ? 'selected' : '' ?>>STARTTLS（通常 587）</option><option value="ssl" <?= field('smtp_encryption') === 'ssl' ? 'selected' : '' ?>>SSL/TLS（通常 465）</option><option value="none" <?= field('smtp_encryption') === 'none' ? 'selected' : '' ?>>不加密（仅无需认证的中继）</option></select></label>
<label class="checkbox-label"><input v-model="auth" id="smtpAuth" name="smtp_auth" type="checkbox" <?= $_SERVER['REQUEST_METHOD'] !== 'POST' || isset($_POST['smtp_auth']) ? 'checked' : '' ?>>SMTP 身份验证</label>
<fieldset  :disabled="!auth" id="smtpCredentials" class="mail-fields">
<label>SMTP 用户名<input name="smtp_username" value="<?= field('smtp_username') ?>" autocomplete="off"></label>
<label>SMTP 密码或授权码<input name="smtp_password" type="password" autocomplete="new-password"></label>
</fieldset></fieldset>
<label>连接超时（秒）<input name="mail_timeout" type="number" min="3" max="60" value="<?= field('mail_timeout', '15') ?>"></label>
</fieldset>
<details><summary>高级地址配置</summary><div class="form">
<label>本站后端 API 地址<input name="api_base" value="<?= field('api_base', '/api') ?>" required></label>
<label>本站访客确认页地址<input name="public_page" value="<?= field('public_page', '/confirm') ?>" required></label>
<label>允许的前端跨域来源（每行一个，同域可留空）<textarea v-pre name="cors_origins"><?= field('cors_origins') ?></textarea></label>
</div></details>
<label class="checkbox-label"><input name="confirm_install" type="checkbox" required>确认保存配置及初始化数据表；已有记录保留，原管理员登录将失效。</label>
<button class="primary-button" type="submit">安装系统</button>
</form><?php endif; ?></section></main><script src="/assets/install.js" defer></script></body></html>
