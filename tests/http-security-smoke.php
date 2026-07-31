<?php
declare(strict_types=1);
function security_check(bool $ok, string $message): void { if (!$ok) throw new RuntimeException($message); }
$root = sys_get_temp_dir().'/qsl-http-security-'.bin2hex(random_bytes(6));
$servers = [];
function security_call(int $port, string $path, ?string $body = null, array $headers = []): array {
    $curl = curl_init('http://127.0.0.1:'.$port.$path);
    curl_setopt_array($curl, [CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 8, CURLOPT_HEADER => true, CURLOPT_HTTPHEADER => array_merge(['Content-Type: application/json'], $headers), CURLOPT_PATH_AS_IS => true]);
    if ($body !== null) curl_setopt($curl, CURLOPT_POSTFIELDS, $body);
    $raw = curl_exec($curl); $status = curl_getinfo($curl, CURLINFO_HTTP_CODE); $length = curl_getinfo($curl, CURLINFO_HEADER_SIZE);curl_close($curl);
    return [$status, substr((string)$raw, $length), substr((string)$raw, 0, $length)];
}
function security_port(): int {
    $socket = stream_socket_server('tcp://127.0.0.1:0'); $port = (int)substr(strrchr(stream_socket_get_name($socket, false), ':'), 1);fclose($socket);return $port;
}
try {
    foreach (['public','backend/api','backend/lib','frontend','tests','docs','database'] as $dir) mkdir($root.'/'.$dir, 0700, true);
    require __DIR__.'/vault-fixture.php';copy_vault_fixture($root);
    foreach (glob(__DIR__.'/../backend/lib/*.php') as $lib) if(basename($lib)!=='platform.php') copy($lib,$root.'/backend/lib/'.basename($lib));
    copy(__DIR__.'/../public/index.php',$root.'/public/index.php');
    copy(__DIR__.'/../backend/api/letter-public.php', $root.'/backend/api/letter-public.php');
    copy(__DIR__.'/../dev-router.php', $root.'/dev-router.php');copy(__DIR__.'/../.htaccess', $root.'/.htaccess');
    file_put_contents($root.'/backend/config.php', '<?php return ["db"=>["host"=>"127.0.0.1"],"app"=>["admin_token"=>""]];');
    file_put_contents($root.'/backend/api/letters.php', '<?php require __DIR__."/../lib/bootstrap.php";handle_cors();header("Cache-Control: no-store");require_admin();json_response(["data"=>"authorized"]);');
    file_put_contents($root.'/backend/api/auth.php', '<?php if(isset($_SERVER["HTTP_X_TEST_LENGTH"]))$_SERVER["CONTENT_LENGTH"]=$_SERVER["HTTP_X_TEST_LENGTH"]==="empty"?"":$_SERVER["HTTP_X_TEST_LENGTH"];require __DIR__."/../lib/bootstrap.php";handle_cors();$a=read_json();json_response(["data"=>$a,"same"=>$a===read_json()]);');
    file_put_contents($root.'/index.php', '<?php echo "fixture-index";');
    file_put_contents($root.'/install.php', '<?php http_response_code(403);echo "fixture-locked";');
    file_put_contents($root.'/frontend/index.html', '<!doctype html><title>fixture</title>Public frontend');
    file_put_contents($root.'/frontend/app.js', 'window.fixture=true;');
    file_put_contents($root.'/frontend/private.php', '<?php echo "must-not-run";');
    file_put_contents($root.'/tests/danger.php', '<?php file_put_contents(__DIR__."/executed","bad");echo "must-not-run";');
    foreach (['docs/private.md','database/schema.sql','server.log','backup.zip','frontend/config.js.bak','.env'] as $name) file_put_contents($root.'/'.$name, 'PRIVATE-FIXTURE');
    $port = security_port();
    $servers[] = proc_open([PHP_BINARY, '-d', 'display_errors=1', '-S', '127.0.0.1:'.$port, '-t', $root, $root.'/dev-router.php'], [['pipe','r'],['file',$root.'/process.log','a'],['file',$root.'/process.log','a']], $pipes, $root);
    for ($i=0;$i<50;$i++) { if (security_call($port, '/letters')[0]===200) break;usleep(100000); }
    $blocked = ['/tests/danger.php','/backend/config.php','/backend/lib/bootstrap.php','/backend/tenant-config/super-public.pem','/docs/private.md','/database/schema.sql','/server.log','/backup.zip','/.env','/.htaccess','/dev-router.php','/frontend/private.php','/frontend/config.js.bak','/backend/api/letters.php/extra','/frontend/../docs/private.md','/%74ests/danger.php','/%252eenv'];
    foreach ($blocked as $path) { $r=security_call($port,$path);security_check(in_array($r[0],[403,404],true),'Dev route exposed: '.$path);security_check(!str_contains($r[1],'PRIVATE-FIXTURE'),'Private content leaked'); }
    security_check(!file_exists($root.'/tests/executed'),'Test PHP executed through HTTP');
    $anonymous=security_call($port,'/api/letters');security_check($anonymous[0]===503,'Empty credentials allowed loopback access');
    security_check(security_call($port,'/api/letters',null,['X-Forwarded-For: 127.0.0.1','Origin: http://localhost'])[0]===503,'Forwarded/local origin bypass');
    foreach (['X-Content-Type-Options: nosniff','Cache-Control: no-store','X-Frame-Options: DENY','Referrer-Policy: no-referrer'] as $header) security_check(stripos($anonymous[2],$header)!==false,'Missing header '.$header);
    file_put_contents($root.'/backend/config.php', '<?php return ["db"=>["host"=>"127.0.0.1"],"app"=>["admin_token"=>"security-fixture"]];');
    security_check(security_call($port,'/api/letters')[0]===401,'Missing token accepted');
    security_check(security_call($port,'/api/letters?token=security-fixture')[0]===401,'Query token accepted');
    security_check(security_call($port,'/api/letters',null,['X-Admin-Token: wrong'])[0]===401,'Wrong token accepted');
    security_check(security_call($port,'/api/letters',null,['X-Admin-Token: security-fixture'])[0]===200,'Valid static token rejected');
    security_check(security_call($port,'/api/auth',json_encode(['nested'=>['name'=>'fixture']]))[0]===200,'Valid object rejected');
    security_check(security_call($port,'/api/auth',null,['X-Test-Length: empty'])[0]===200,'Empty FastCGI content length rejected');
    security_check(security_call($port,'/api/auth',null,['X-Test-Length: 0'])[0]===200,'Zero content length rejected');
    foreach (['-1','invalid','1048577'] as $length) security_check(security_call($port,'/api/auth',null,['X-Test-Length: '.$length])[0]===413,'Invalid content length accepted');
    security_check(security_call($port,'/api/auth',json_encode(['value'=>str_repeat('x',1048576)]),['X-Test-Length: empty'])[0]===413,'Empty content length bypassed stream limit');
    $repeat=json_decode(security_call($port,'/api/auth','{"username":"fixture"}')[1],true);security_check($repeat['same']===true,'Body cannot be read twice');
    foreach (['[]','null','true','"text"','{bad',str_repeat('{"a":',40).'1'.str_repeat('}',40)] as $body) security_check(security_call($port,'/api/auth',$body)[0]===400,'Invalid JSON accepted');
    security_check(security_call($port,'/api/auth',json_encode(['value'=>str_repeat('x',1048576)]))[0]===413,'Oversized JSON accepted');
    foreach (['','?token[]=a','?token=abc','?token='.str_repeat('a',33),'?token='.str_repeat('a',32).'%0A'] as $query) {
        $r=security_call($port,'/api/letter-public'.$query);security_check($r[0]===400,'Malformed public token accepted');security_check(!str_contains($r[1],'Warning')&&!str_contains($r[1],$root),'PHP details leaked');
    }
    $apache = getenv('QSL_TEST_APACHE') ?: 'D:/xampp/apache/bin/httpd.exe';
    if (is_file($apache)) {
        $apacheRoot = str_replace('\\','/',dirname(dirname($apache)));$site=str_replace('\\','/',$root);$apachePort=security_port();
        $conf='ServerRoot "'.$apacheRoot.'"'."\nListen 127.0.0.1:$apachePort\nServerName 127.0.0.1\n";
        foreach (['authz_core','rewrite','headers','mime','dir'] as $module) $conf.="LoadModule {$module}_module modules/mod_$module.so\n";
        $phpRoot=str_replace('\\','/',dirname(PHP_BINARY));
        $conf.='LoadModule php_module "'.$phpRoot.'/php8apache2_4.dll"'."\nAddHandler application/x-httpd-php .php\nPHPIniDir \"".$phpRoot."\"\n";
        $conf.='DocumentRoot "'.$site.'"'."\nErrorLog \"$site/apache-error.log\"\nPidFile \"$site/apache.pid\"\n";
        $conf.="<Directory \"$site\">\nAllowOverride All\nRequire all granted\n</Directory>\n";
        file_put_contents($root.'/apache.conf',$conf);
        $servers[]=proc_open([$apache,'-X','-f',$root.'/apache.conf'],[['pipe','r'],['file',$root.'/apache-process.log','a'],['file',$root.'/apache-process.log','a']],$pipes,$root);
        for($i=0;$i<50;$i++){if(security_call($apachePort,'/letters')[0]===200)break;usleep(100000);}
        security_check(security_call($apachePort,'/letters')[0]===200,'Apache rules reject public HTML');
        security_check(security_call($apachePort,'/assets/app.js')[0]===200,'Apache rules reject JS');
        foreach($blocked as $path)security_check(in_array(security_call($apachePort,$path)[0],[400,403,404],true),'Apache exposed '.$path);
        security_check(stripos(security_call($apachePort,'/letters')[2],'X-Content-Type-Options: nosniff')!==false,'Apache security headers missing');
        echo "PASS: real Apache .htaccess deny rules and public static assets. PHP front controller in isolated Apache fixture.\n";
    } else echo "SKIP: Apache binary unavailable.\n";
    echo "PASS: allowlist router, private/test/config denial, fail-closed authentication including loopback/proxy, headers, bounded JSON, JSON shape/depth, cached body, malformed public tokens. No production database or mail access.\n";
} finally {
    foreach($servers as $server)if(is_resource($server)){proc_terminate($server);proc_close($server);}
    if(is_dir($root)){
        $items=new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root,FilesystemIterator::SKIP_DOTS),RecursiveIteratorIterator::CHILD_FIRST);
        foreach($items as $item){if($item->isDir())rmdir($item->getPathname());else unlink($item->getPathname());}rmdir($root);
    }
}
