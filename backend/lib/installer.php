<?php
declare(strict_types=1);
require_once __DIR__.'/password-policy.php';

function install_permission_issues(string $root): array
{
    clearstatcache();
    $issues = [];
    foreach (['backend', 'frontend'] as $directory) {
        $path = $root . '/' . $directory;
        if (!is_dir($path) || !is_writable($path)) {
            $issues[] = $directory . ' 目录不存在或没有写入权限，请检查服务器权限后刷新。';
        }
    }
    foreach (['backend/config.php', 'frontend/config.js', 'backend/.install.guard.php'] as $file) {
        $path = $root . '/' . $file;
        if (file_exists($path) && (!is_file($path) || !is_readable($path) || !is_writable($path))) {
            $issues[] = $file . ' 无法读写，请检查文件权限后刷新。';
        }
    }
    return $issues;
}

function install_value(array $input, string $key, string $default = ''): string
{
    if (!isset($input[$key])) { return $default; }
    if (!is_string($input[$key])) { throw new RuntimeException('输入格式不正确。'); }
    return trim($input[$key]);
}

function install_url(string $value, bool $relative = false): string
{
    if ($relative && in_array($value, ['../backend/api', 'confirm.html'], true)) { return $value; }
    $parts = parse_url($value);
    if (!$parts || !in_array($parts['scheme'] ?? '', ['http', 'https'], true) || empty($parts['host']) || isset($parts['user']) || isset($parts['pass']) || isset($parts['query']) || isset($parts['fragment'])) {
        throw new RuntimeException('网址必须为完整的 HTTP/HTTPS 地址，不能包含账号、查询参数或片段。');
    }
    return rtrim($value, '/');
}

function install_config(array $input): array
{
    $name = install_value($input, 'site_name');
    $user = install_value($input, 'admin_username');
    $email = install_value($input, 'admin_email');
    if ($email !== '' && !filter_var($email, FILTER_VALIDATE_EMAIL)) { throw new RuntimeException('管理员邮箱格式不正确。'); }
    $password = $input['admin_password'] ?? '';
    if ($name === '' || strlen($name) > 180 || !preg_match('/^[a-zA-Z0-9_.@-]{3,64}$/D', $user)) {
        throw new RuntimeException('请填写本站名称；管理员账号应为 3–64 位字母、数字或 _.@-。');
    }
    if (!qsl_password_valid($password)) throw new RuntimeException(QSL_PASSWORD_RULE);
    if ($password !== ($input['admin_password_confirm'] ?? null)) throw new RuntimeException('两次密码不一致。');
    $host = install_value($input, 'db_host');
    if(!in_array(strtolower($host),['127.0.0.1','localhost','::1'],true))throw new RuntimeException('当前为本地求戳信开发版本，只允许本地数据库。');
    $database = install_value($input, 'db_name');
    $dbUser = install_value($input, 'db_username');
    if (!is_string($input['db_password'] ?? '')) { throw new RuntimeException('数据库密码格式不正确。'); }
    $port = filter_var($input['db_port'] ?? '', FILTER_VALIDATE_INT, ['options' => ['min_range' => 1, 'max_range' => 65535]]);
    if (!preg_match('/^[a-zA-Z0-9.:-]+$/D', $host) || !preg_match('/^[a-zA-Z0-9_]{1,64}$/D', $database) || !$port || $dbUser === '') {
        throw new RuntimeException('数据库主机、端口、库名或用户名格式不正确。');
    }
    $api = install_url(install_value($input, 'api_base', '../backend/api'), true);
    $public = install_url(install_value($input, 'public_page', 'confirm.html'), true);
    $origins = [];
    foreach (preg_split('/[\r\n,]+/', install_value($input, 'cors_origins')) as $origin) {
        if (trim($origin) === '') { continue; }
        $origin = install_url(trim($origin));
        if (parse_url($origin, PHP_URL_PATH)) { throw new RuntimeException('跨域来源只填写协议、域名和端口。'); }
        $origins[] = $origin;
    }
    return [
        'backend' => [
            'db' => ['host' => $host, 'port' => $port, 'database' => $database, 'username' => $dbUser, 'password' => (string) ($input['db_password'] ?? ''), 'charset' => 'utf8mb4'],
            'app' => ['product'=>'postmark','local_only'=>true,'site_name' => $name, 'timezone' => 'Asia/Hong_Kong', 'cors_allowed_origins' => $origins, 'admin_token' => '', 'installed' => true, 'admin_username' => $user, 'admin_email' => $email, 'admin_password_hash' => password_hash($password, PASSWORD_DEFAULT), 'auth_version' => bin2hex(random_bytes(32))],
            'mail' => install_mail_config($input, $name),
        ],
        'frontend' => ['product'=>'postmark','apiBase' => $api, 'publicPage' => $public, 'adminToken' => ''],
    ];
}

function install_mail_config(array $input, string $siteName): array
{
    $mail = ['enabled' => false, 'transport' => 'smtp', 'host' => '', 'port' => 587, 'encryption' => 'tls', 'auth' => true, 'username' => '', 'password' => '', 'from_address' => '', 'from_name' => $siteName, 'reply_to' => '', 'timeout' => 15];
    if (!isset($input['mail_enabled'])) { return $mail; }
    $mail['enabled'] = true;
    $mail['transport'] = install_value($input, 'mail_transport', 'smtp');
    if (!in_array($mail['transport'], ['smtp', 'mail'], true)) { throw new RuntimeException('不支持的发信方式。'); }
    $mail['from_address'] = install_value($input, 'mail_from_address');
    $mail['from_name'] = install_value($input, 'mail_from_name') ?: $siteName;
    $mail['reply_to'] = install_value($input, 'mail_reply_to');
    if (!filter_var($mail['from_address'], FILTER_VALIDATE_EMAIL) || ($mail['reply_to'] !== '' && !filter_var($mail['reply_to'], FILTER_VALIDATE_EMAIL)) || preg_match('/[\r\n]/', $mail['from_name'])) {
        throw new RuntimeException('请填写有效发件人和回复邮箱，发件人名称不能包含换行。');
    }
    $mail['timeout'] = filter_var($input['mail_timeout'] ?? '15', FILTER_VALIDATE_INT, ['options' => ['min_range' => 3, 'max_range' => 60]]);
    if (!$mail['timeout']) { throw new RuntimeException('发信超时须为 3–60 秒。'); }
    if ($mail['transport'] === 'smtp') {
        $mail['host'] = install_value($input, 'smtp_host');
        $mail['port'] = filter_var($input['smtp_port'] ?? '587', FILTER_VALIDATE_INT, ['options' => ['min_range' => 1, 'max_range' => 65535]]);
        $mail['encryption'] = install_value($input, 'smtp_encryption', 'tls');
        $mail['auth'] = isset($input['smtp_auth']);
        if (!preg_match('/^(?:[a-zA-Z0-9][a-zA-Z0-9.-]*|\[[a-fA-F0-9:]+\])$/D', $mail['host']) || !$mail['port'] || !in_array($mail['encryption'], ['tls', 'ssl', 'none'], true)) {
            throw new RuntimeException('请检查 SMTP 主机、端口和加密方式。');
        }
        if ($mail['auth']) {
            $mail['username'] = install_value($input, 'smtp_username');
            $mail['password'] = $input['smtp_password'] ?? '';
            if ($mail['username'] === '' || !is_string($mail['password']) || $mail['password'] === '') { throw new RuntimeException('启用 SMTP 身份验证时须填写用户名和密码或授权码。'); }
            if ($mail['encryption'] === 'none') { throw new RuntimeException('SMTP 身份验证请使用 STARTTLS 或 SSL/TLS。'); }
        }
    }
    return $mail;
}

function run_install(string $root, array $input): void
{
    require_once __DIR__.'/operations-lock.php';
    $operations=new QslOperationsLock($root);
    require_once __DIR__.'/key-integrity.php';require_once __DIR__.'/credential-vault.php';
    qsl_guard_startup($root);
    require_once __DIR__ . '/schema.php';
    $lock = $root . '/backend/install.lock';
    if (file_exists($lock)) { throw new RuntimeException('系统已经安装，安装入口已锁定。'); }
    $issues = install_permission_issues($root);
    if ($issues) { throw new RuntimeException(implode(' ', $issues)); }
    $guard = fopen($root . '/backend/.install.guard.php', 'c+');
    if (!$guard || !flock($guard, LOCK_EX | LOCK_NB)) { throw new RuntimeException('另一个安装正在执行，请稍后重试。'); }
    $temps = [];
    $previous = [];
    try {
        if (file_exists($lock)) { throw new RuntimeException('系统已经安装，安装入口已锁定。'); }
        $config = install_config($input);
        foreach (['pdo_mysql', 'session', 'openssl', 'curl', 'mbstring', 'gd', 'sodium'] as $extension) {
            if (!extension_loaded($extension)) { throw new RuntimeException('缺少 PHP 扩展：' . $extension); }
        }
        $db = $config['backend']['db'];
        $pdo = new PDO(sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4', $db['host'], $db['port'], $db['database']), $db['username'], $db['password'], [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 10]);
        // Refuse the previous application's business database.
        $probe = $pdo->query("SHOW TABLES LIKE 'TABLE_HRD_CONTACTS_V01'");
        if ($probe->fetchColumn()) { throw new RuntimeException('这是其他业务数据库，请选择求戳信专用数据库。'); }
        $files = [
            $root . '/backend/config.php' => "<?php\nreturn " . var_export($config['backend'], true) . ";\n",
            $root . '/frontend/config.js' => 'window.QSL_CONFIG = ' . json_encode($config['frontend'], JSON_UNESCAPED_SLASHES | JSON_HEX_TAG | JSON_HEX_AMP | JSON_THROW_ON_ERROR) . ";\n",
        ];
        // Stage configuration in PHP files so partially written secrets cannot be downloaded.
        foreach ($files as $target => $content) {
            $temp = dirname($target) . '/.install-' . bin2hex(random_bytes(8)) . '.php';
            if (file_put_contents($temp, $content, LOCK_EX) === false) { throw new RuntimeException('配置目录不可写。'); }
            @chmod($temp, 0600);
            $temps[$target] = $temp;
        }
        ensure_qsl_schema($pdo, $root);
        vault_initialize($root,$pdo);
        require_once __DIR__.'/secure-config.php';
        $target=$root.'/backend/config.php';
        if(file_put_contents($temps[$target],migration_config_code($target,$root,$config['backend']),LOCK_EX)===false)throw new RuntimeException('无法保存加密配置。');
        foreach ($temps as $target => $temp) {
            $previous[$target] = is_file($target) ? file_get_contents($target) : null;
            if (!rename($temp, $target)) { throw new RuntimeException('无法保存配置文件，请检查目录权限。'); }
            @chmod($target, $target === $root . '/frontend/config.js' ? 0644 : 0600);
        }
        if (file_put_contents($lock, 'Installed ' . gmdate('c') . "\n", LOCK_EX) === false) { throw new RuntimeException('无法写入安装锁。'); }
    } catch (Throwable $error) {
        foreach ($previous as $target => $content) {
            if ($content === null) { @unlink($target); } else { file_put_contents($target, $content, LOCK_EX); }
        }
        if ($error instanceof PDOException) { throw new RuntimeException('数据库连接或建表失败，请检查连接信息和 CREATE 权限。已有业务数据不会被清空。'); }
        throw $error;
    } finally {
        foreach ($temps as $temp) { if (is_file($temp)) { @unlink($temp); } }
        flock($guard, LOCK_UN);
        fclose($guard);
    }
}
