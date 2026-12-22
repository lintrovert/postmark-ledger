<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit(1);
require_once __DIR__.'/fixture-password.php';
$preview = ($argv[1]??'')==='--preview';

// Windows 的 MariaDB 安装工具只在临时目录初始化，不安装系统服务，也不使用已有数据库。
$mysql = getenv('POSTMARK_TEST_MYSQL_HOME') ?: 'D:/xampp/mysql';
if (!is_file($mysql.'/bin/mysql_install_db.exe') || !is_file($mysql.'/bin/mysqld.exe')) {
    throw new RuntimeException('请将 POSTMARK_TEST_MYSQL_HOME 指向 Windows MariaDB 安装目录。');
}
$base = realpath(sys_get_temp_dir());
if (!$base || !is_dir($base)) throw new RuntimeException('找不到系统临时目录。');
$root = $base.DIRECTORY_SEPARATOR.'postmark-ai-'.bin2hex(random_bytes(10));
if (!mkdir($root, 0700)) throw new RuntimeException('无法创建隔离目录。');
$checks = 0;
$children = [];
function verify(bool $ok, string $why): void {
    global $checks;
    if (!$ok) throw new RuntimeException($why);
    ++$checks;
}
function free_port(): int {
    $socket = stream_socket_server('tcp://127.0.0.1:0');
    $port = (int)substr(strrchr(stream_socket_get_name($socket, false), ':'), 1);
    fclose($socket);
    return $port;
}
function fixture_process(array $args, string $name) {
    global $root;
    $log = ['file', "$root/$name.log", 'a'];
    $process = proc_open($args, [['file', 'NUL', 'r'], $log, $log], $pipes, $root, null, ['bypass_shell'=>true]);
    if (!$process) throw new RuntimeException("无法启动 $name");
    return $process;
}
function fixture_server(string $router, string $name): int {
    global $root, $children;
    $port = free_port();
    $process = fixture_process([PHP_BINARY, '-d', 'extension=sodium', '-S', "127.0.0.1:$port",
        '-t', "$root/public", $router], $name);
    $children[] = $process;
    for ($i=0; $i<60 && proc_get_status($process)['running']; $i++) {
        $s = @fsockopen('127.0.0.1', $port, $errno, $errstr, 0.1);
        if ($s) { fclose($s); return $port; }
        usleep(50000);
    }
    throw new RuntimeException("$name 没有就绪。");
}
function request_api(string $path, string $token, ?array $body=null, int $expected=200, string $method=''): array {
    global $port;
    $curl = curl_init("http://127.0.0.1:$port/api/$path");
    curl_setopt_array($curl, [
        CURLOPT_RETURNTRANSFER=>true, CURLOPT_PROXY=>'', CURLOPT_TIMEOUT=>15,
        CURLOPT_HTTPHEADER=>['Content-Type: application/json', 'X-Admin-Token: '.$token],
        CURLOPT_CUSTOMREQUEST=>$method ?: ($body===null ? 'GET' : 'POST')
    ]);
    if ($body!==null) curl_setopt($curl, CURLOPT_POSTFIELDS, json_encode($body, JSON_THROW_ON_ERROR));
    $raw = curl_exec($curl);
    $status = curl_getinfo($curl, CURLINFO_HTTP_CODE);
    $json = json_decode((string)$raw, true);
    verify($status===$expected && is_array($json), "$path 应返回 {$expected}，实际 $status ".($json['error']??''));
    return $json;
}

function prepare_preview(string $root): void {
    // 仅复制预览页使用的公开文件。排除原站点的配置、安装脚本及任何用户上传内容。
    $source = realpath(__DIR__.'/../frontend');
    $assets = [
        'index.html','login.html','appearance.js','styles.css','login.css','modern.css','postmark.css','workspace.css',
        'account.html','account.js','account-audit.js','account-verification.js','tracking-settings.js','password-policy.js','letter-ai-settings.js',
        'config.example.js','i18n-catalog.js','i18n.js','browser-session.js','site.js','login.js','date-time.js',
        'postmark-ui.js','qr.js','unit-scanner.js','unit-events-ui.js','pool-allocation.js','pool-editor.js',
        'downloaded-areas.js','post-office-lookup.js','tracking.js','record-fields.js','record-list.js','postmark.js',
        'letter-ai.js','letter-ai.css','vendor/jsqr/jsQR.js','vendor/vue/vue.global.prod.js',
        'vendor/qrcode-generator/qrcode.js','vendor/lucide/*.svg','vendor/lucide/navigation/*.svg'
    ];
    foreach ($assets as $mask) {
        $files = glob("$source/$mask");
        if (!$files) throw new RuntimeException("缺少预览资源 $mask");
        foreach ($files as $file) {
            $path = realpath($file);
            if (!$path || $path!==str_replace('/', DIRECTORY_SEPARATOR, $file)) throw new RuntimeException('前端路径异常。');
            $target = "$root/frontend/".substr($path, strlen($source)+1);
            if (!is_dir(dirname($target))) mkdir(dirname($target), 0700, true);
            if (!copy($path, $target)) throw new RuntimeException('预览资源复制失败。');
        }
    }
    copy("$root/frontend/config.example.js", "$root/frontend/config.js");
    // Cookie 跨端口共享。临时站点另用独立名称，预览登录不覆盖浏览器已有的会话。
    $session = "$root/backend/lib/browser-session.php";
    file_put_contents($session, str_replace('postmark_browser_session', 'preview_'.bin2hex(random_bytes(8)), file_get_contents($session)));
    file_put_contents("$root/preview.php", <<<'PHP'
<?php
$path = parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH);
$allowed = ['/','/login','/letters','/account','/api/auth','/api/site','/api/letters','/api/letter-pool','/api/letter-images','/api/letter-ai','/api/letter-ai-settings'];
if ($_SERVER['REQUEST_METHOD']==='GET') array_push($allowed,'/api/account','/api/appearance');
if ($path==='/api/post-offices') {
    $body = json_decode(file_get_contents('php://input'), true);
    if (in_array($body['action']??'', ['address-book','regional-postcode','spb-search'], true)) $allowed[] = $path;
}
if ($path==='/api/office-directory' && $_SERVER['REQUEST_METHOD']==='GET') $allowed[] = $path;
if (!in_array($path, $allowed, true) && !str_starts_with($path, '/assets/')) {
    http_response_code(404);
    header('Content-Type: application/json');
    exit('{"error":"临时预览仅开放本地建单功能。"}');
}
require __DIR__.'/dev-router.php';
PHP);
}

try {
    foreach (['backend/api','backend/lib','backend/data/postcodes','backend/tenant-config','frontend','database','public'] as $dir) {
        mkdir("$root/$dir", 0700, true);
    }
    foreach (['backend/api/*.php','backend/lib/*.php','backend/data/postcodes/regions.json','backend/data/spb-areas.json',
        'backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh','database/*.sql','public/index.php','dev-router.php'] as $mask) {
        foreach (glob(__DIR__.'/../'.$mask) as $file) copy($file, "$root/".dirname($mask).'/'.basename($file));
    }
    require "$root/backend/lib/installer.php";
    require "$root/backend/lib/postmark-spb.php";
    $catalog = new PDO('sqlite:'.SPB_DATABASE);
    spb_schema($catalog);
    $catalog->exec("INSERT INTO offices VALUES('test1','滕王阁模拟邮局','江西省 南昌市','江西省南昌市模拟街一号','330001')");
    $catalog = null;

    $dbPort = free_port();
    $secret = bin2hex(random_bytes(18));
    $init = fixture_process([$mysql.'/bin/mysql_install_db.exe', "--datadir=$root/mysql",
        "--password=$secret", "--port=$dbPort"], 'init');
    if (proc_close($init)!==0) throw new RuntimeException('临时数据库初始化失败。');
    $db = fixture_process([$mysql.'/bin/mysqld.exe', '--no-defaults', "--basedir=$mysql",
        "--datadir=$root/mysql", "--tmpdir=$root", "--pid-file=$root/test.pid", '--console',
        '--bind-address=127.0.0.1', "--port=$dbPort"], 'mysqld');
    $children[] = $db;
    for ($i=0; $i<150 && proc_get_status($db)['running']; $i++) {
        if (is_file("$root/test.pid") && (int)file_get_contents("$root/test.pid")===proc_get_status($db)['pid']) {
            try {
                $connection = new PDO("mysql:host=127.0.0.1;port=$dbPort;charset=utf8mb4", 'root', $secret);
                break;
            } catch (PDOException $e) { /* 等待独立实例开放连接。 */ }
        }
        usleep(100000);
    }
    verify(isset($connection) && realpath($connection->query('SELECT @@datadir')->fetchColumn())===realpath("$root/mysql"),
        '没有连到本次启动的临时数据库。');
    $pdo = $connection;
    $pdo->exec('CREATE DATABASE postmark_ai CHARACTER SET utf8mb4');
    $pdo->exec('USE postmark_ai');
    $username = 'test'.bin2hex(random_bytes(5));
    $password = fixture_password('ai-owner');
    run_install($root, [
        'site_name'=>'模拟求戳', 'db_host'=>'127.0.0.1', 'db_port'=>$dbPort, 'db_name'=>'postmark_ai',
        'db_username'=>'root', 'db_password'=>$secret, 'admin_username'=>$username,
        'admin_password'=>$password, 'admin_password_confirm'=>$password
    ]);
    putenv('POSTMARK_SITE_HOST');
    putenv('POSTMARK_AI_KEY=fixture-private-key');
    putenv('POSTMARK_AI_TIMEOUT=10');
    putenv('POSTMARK_AI_ENABLED=1');
    putenv('POSTMARK_AI_MODEL=mock-postmark');
    $mock = fixture_server(__DIR__.'/letter-ai-mock-router.php', 'mock');
    putenv("POSTMARK_AI_URL=http://127.0.0.1:$mock/v1/chat/completions?mode=settings");
    if ($preview) {
        prepare_preview($root);
        $port = fixture_server("$root/preview.php", 'api');
        if (stream_isatty(STDOUT)) {
            echo "求戳信 · 本机隔离预览\n\n登录地址    http://127.0.0.1:$port/login\n临时账号    $username\n临时密码    $password\n\n";
            echo "登录后选择「新增求戳信」→「AI 留言建单」→「填入示例」。\n";
            echo "可在「设置」→「AI 模型配置」试用模拟密钥 demo-key，请勿输入真实密钥。\n";
        } else {
            echo json_encode(['url'=>"http://127.0.0.1:$port",'username'=>$username,'password'=>$password], JSON_UNESCAPED_SLASHES)."\n";
        }
        echo "模拟模型仅演示南昌滕王阁样例。请只用合成信息。按回车结束并清理临时站点。\n";
        fflush(STDOUT);
        fgets(STDIN);
        return;
    }
    $port = fixture_server("$root/dev-router.php", 'api');
    $token = request_api('auth', '', ['username'=>$username,'password'=>$password])['data']['token'];
    echo "已启动临时 MariaDB、合成 FTS5 名录和本地 HTTP 模拟模型。\n";

    $message = ['action'=>'extract', 'previous'=>null,
        'message'=>'帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，收到后和之前的东西一起寄回来'];
    require __DIR__.'/letter-ai-settings-cases.php';
    verify_ai_settings($root,$token,$message);
    request_api('letter-ai', '', $message, 401);
    $info = request_api('letter-ai', $token)['data'];
    verify($info['enabled'] && $info['model']==='mock-postmark' && !isset($info['key']) && !isset($info['url']), '模型配置不应包含密钥或地址。');
    request_api('letter-ai', $token, ['action'=>'create']+$message, 422);
    request_api('letter-ai', $token, ['message'=>str_repeat('甲',4001)]+$message, 422);
    $initial = request_api('letter-ai', $token, $message)['data'];
    verify($initial['draft']['total_quantity']===2 && $initial['draft']['nearby'], '应解析两件与附近要求。');
    verify(array_column($initial['candidates'], 'institution_name')===['滕王阁模拟邮局'], '模拟名录匹配失败。');
    $missing = ['keyword'=>'不存在的模拟邮局']+$initial['draft'];
    $none = request_api('letter-ai', $token, ['action'=>'search','draft'=>$missing])['data'];
    verify($none['candidates']===[] && $none['warnings'], '无匹配时不应编造地址。');
    request_api('letter-ai', $token, ['previous'=>['address'=>'fixture-private']+$initial['draft']]+$message, 422);
    $update = request_api('letter-ai', $token, ['action'=>'extract','message'=>'风景戳再加两张','previous'=>$initial['draft']])['data'];
    $draft = $update['draft'];
    verify($draft['total_quantity']===4 && array_column($draft['items'], 'quantity')===[3,1], '补充应只增加风景戳数量。');
    $office = $update['candidates'][0];
    $items = [];
    foreach ($draft['items'] as $index=>$item) {
        $items[] = ['name'=>$item['name'], 'stamp_name'=>$item['stamp_name'], 'stamp_number'=>(string)($index+1),
            'quantity'=>$item['quantity'], 'mailing_mode'=>'enclosed'];
    }
    $input = [
        'record_kind'=>'postmark', 'institution_name'=>$office['institution_name'], 'address'=>$office['address'],
        'postal_code'=>$office['postal_code'], 'destination_scope'=>'domestic', 'requested_postmark'=>'风景戳、普通日戳',
        'notes'=>$draft['return_request'], 'ai_draft'=>[
            'id'=>date('Ymd').bin2hex(random_bytes(10)), 'confirmed'=>true, 'total_quantity'=>4, 'items'=>$items,
            'members'=>[
                ['display_name'=>'模拟甲', 'email'=>'a@example.test','return_address'=>'模拟甲回邮地址','quantities'=>[2,0]],
                ['display_name'=>'模拟乙', 'email'=>'b@example.test','return_address'=>'模拟乙回邮地址','quantities'=>[0,1]]
            ], 'plan'=>['stamp_type'=>'混合']
        ]
    ];
    $count = static fn(string $table): int => (int)$pdo->query("SELECT COUNT(*) FROM postmark_$table")->fetchColumn();
    verify($count('letters')===0 && $count('units')===0, '解析和补充不应写入业务表。');
    request_api('letters', '', $input, 401);
    foreach ([['confirmed'=>false], ['total_quantity'=>5], ['items'=>[]], ['id'=>'invalid']] as $change) {
        $bad = $input;
        $bad['ai_draft'] = $change + $bad['ai_draft'];
        request_api('letters', $token, $bad, 422);
    }
    request_api('letters', $token, ['sent_date'=>date('Y-m-d')]+$input, 422);
    request_api('letters', $token, ['address'=>'']+$input, 422);
    request_api('letters', $token, ['record_kind'=>'postcard']+$input, 422);
    $bad = $input;
    $bad['ai_draft']['members'][0]['quantities'] = [4,0];
    request_api('letters', $token, $bad, 422);

    // 在最后同步参与人可见内容时让数据库失败，验证整笔事务，包括已生成的单件与身份，全部回滚。
    $pdo->exec("CREATE TRIGGER test_rollback BEFORE INSERT ON postmark_pool_shares FOR EACH ROW
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='模拟同步失败'");
    request_api('letters', $token, $input, 503);
    $pdo->exec('DROP TRIGGER test_rollback');
    foreach (['letters','destinations','pool_plans','pool_items','units','pool_members','pool_allocations','pool_identities','pool_shares'] as $table) {
        verify($count($table)===0, "回滚后 {$table} 不应有数据。");
    }

    $letter = request_api('letters', $token, $input, 201)['data'];
    verify($letter['status']==='pending' && $letter['destination_scope']==='domestic' && $letter['notes']===$draft['return_request'], '应保存待寄信件与寄回备注。');
    $duplicate = request_api('letters', $token, $input, 409);
    verify(str_contains($duplicate['error'], $letter['letter_no']) && $count('letters')===1, '重复提交应提示原单号。');
    request_api('letters?id='.$letter['id'], $token, $input, 422, 'PUT');
    $poolPath = 'letter-pool?letter_id='.$letter['id'];
    $pool = request_api($poolPath, $token)['data'];
    verify(count($pool['units'])===4 && count(array_unique(array_column($pool['units'], 'code')))===4, '单件编码应有四个且唯一。');
    verify(array_column($pool['items'], 'retained')===[1,0] && array_column($pool['items'], 'allocated')===[2,1], '合寄分配与自留数量应准确。');
    verify(array_column($pool['members'], 'display_name')===['模拟甲','模拟乙'] && $count('pool_shares')===2 && !$count('pool_notices'), '合寄成员和分享应保存，不能自动通知。');
    $save = $input['ai_draft'];
    $save['revision'] = $letter['revision'];
    foreach ($pool['items'] as $index=>$item) $save['items'][$index]['id'] = $item['id'];
    unset($save['confirmed'], $save['id'], $save['total_quantity']);
    $edited = request_api($poolPath, $token, $save, 200, 'PUT')['data'];
    verify(array_column($edited['units'], 'public_token')===array_column($pool['units'], 'public_token'), '常规编辑明细不应改变二维码。');
    request_api($poolPath, $token, $save, 409, 'PUT');
    $same = request_api('letter-ai', $token, $message)['data'];
    verify(str_contains(implode('', $same['warnings']),$letter['letter_no']), '应提示本账号下的相似未回收信件。');
    $review = ['action'=>'review', 'draft'=>$missing, 'office'=>['institution_name'=>$office['institution_name'],'address'=>$office['address']]];
    verify(request_api('letter-ai', $token, $review)['data']['similar']===$letter['letter_no'], '手填网点应根据最终地址复查重复。');
    $review['office']['address']='模拟另一地址';
    verify(request_api('letter-ai', $token, $review)['data']['similar']===null, '同名异址应区分。');

    $account = ['username'=>'fixture-member','password'=>fixture_password('ai-member')];
    $user = request_api('platform', $token, ['action'=>'create']+$account, 201)['data'];
    $member = request_api('auth', '', $account)['data']['token'];
    foreach (['GET','POST','PUT'] as $method) request_api('letter-ai-settings',$member,null,403,$method);
    verify(request_api('letter-ai',$member)['data']['can_manage']===false,'普通账号不应显示全站模型设置入口。');
    $other = request_api('letter-ai', $member, $message)['data'];
    verify(!str_contains(json_encode($other), $letter['letter_no']), '其他账号不能读到相似信件。');
    $otherLetter = request_api('letters', $member, $input, 201)['data'];
    verify($otherLetter['tenant_id']===$user['id'] && $count('letters')===1, '同一草稿编号在不同账号内应独立。');
    foreach ([['manage_records'=>false], ['manage_records'=>true, 'cards'=>false]] as $permissions) {
        request_api('platform', $token, ['action'=>'permissions','id'=>$user['id'],'permissions'=>$permissions]);
        request_api('letter-ai', $member, $message, 403);
        request_api('letters', $member, $input, 403);
    }
    $plain = request_api('letters', $token, ['institution_name'=>'普通模拟邮局'], 201)['data'];
    verify($plain['revision']===1 && $count('letters')===2, '常规新增求戳信应保持原有流程。');
    $solo = $input;
    $solo['ai_draft']['id'] = date('Ymd').bin2hex(random_bytes(10));
    $solo['ai_draft']['members'] = [];
    $own = request_api('letters', $token, $solo, 201)['data'];
    $kept = request_api('letter-pool?letter_id='.$own['id'], $token)['data'];
    verify(!$kept['members'] && array_column($kept['items'],'retained')===[3,1] && $count('pool_shares')===4, '本人自留不应新增分享。');
    echo "通过 {$checks} 项建单、权限、事务和合寄检查。\n";
} finally {
    foreach (array_reverse($children) as $process) {
        if ($process===$db && isset($pdo)) {
            try { $pdo->exec('SHUTDOWN'); } catch (PDOException $e) { /* 空闲连接可能已过期，仍只关闭本次子进程。 */ }
            for ($i=0; $i<100 && proc_get_status($process)['running']; $i++) usleep(50000);
        }
        if (proc_get_status($process)['running']) proc_terminate($process);
        proc_close($process);
    }
    if (realpath($root)!==$root || dirname($root)!==$base || !preg_match('/^postmark-ai-[a-f0-9]{20}$/D', basename($root))) {
        throw new RuntimeException('临时目录路径异常，已停止清理。');
    }
    $all = new RecursiveDirectoryIterator($root, FilesystemIterator::SKIP_DOTS);
    foreach (new RecursiveIteratorIterator($all, RecursiveIteratorIterator::CHILD_FIRST) as $file) {
        $path = $file->getPathname();
        if ($file->isLink() || !str_starts_with((string)realpath($path), $root.DIRECTORY_SEPARATOR)) {
            throw new RuntimeException('临时目录包含意外路径。');
        }
        if ($file->isDir()) rmdir($path);
        else { chmod($path, 0600); unlink($path); }
    }
    rmdir($root);
}
