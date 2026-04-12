Set-StrictMode -Version Latest
$ErrorActionPreference='Stop'
$project=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$fixture=Join-Path ([IO.Path]::GetTempPath()) ('postmark-launcher-'+[guid]::NewGuid().ToString('N')+' space & (1) '+[char]0x6D4B+[char]0x8BD5)
$checks=0;$owned=$null;$guard=$null;$occupied=$null;$port=0
$oldScanDir=$env:PHP_INI_SCAN_DIR
function Check($Condition,[string]$Label){if(!$Condition){throw "Check failed: $Label"};$script:checks++}
function Call-Launcher([string]$Operation,[string[]]$Extra=@()){
    # A PowerShell native pipeline waits for descendant processes too. Wait for the launcher only.
    $out=Join-Path $fixture ('result-'+[guid]::NewGuid().ToString('N')+'.json')
    $arguments=@('-NoProfile','-ExecutionPolicy','RemoteSigned','-File',(Join-Path $fixture 'scripts/local-services.ps1'),'-Action',$Operation,'-WebOnly','-Port',[string]$script:port,'-Json')+$Extra
    $line=($arguments|ForEach-Object {'"'+$_+'"'}) -join ' '
    $runner=Start-Process -FilePath powershell.exe -ArgumentList $line -WindowStyle Hidden -RedirectStandardOutput $out -RedirectStandardError "$out.err" -PassThru
    if(!$runner.WaitForExit(45000)){Stop-Process -Id $runner.Id;throw 'Launcher timed out'}
    $runner.Refresh();$code=$runner.ExitCode
    try{$reply=Get-Content -LiteralPath $out -Raw -Encoding UTF8|ConvertFrom-Json}catch{throw 'Launcher did not return JSON'}
    return @{code=$code;data=$reply}
}
try{
    New-Item -ItemType Directory -Path $fixture | Out-Null
    foreach($dir in @('scripts','backend/cli','backend/lib','backend/tenant-config','public')){New-Item -ItemType Directory -Path (Join-Path $fixture $dir) | Out-Null}
    foreach($file in @('scripts/local-services.ps1','backend/cli/local-runtime.php','backend/lib/key-integrity.php','backend/tenant-config/super-public.pem','backend/tenant-config/super-public.ssh')){Copy-Item -LiteralPath (Join-Path $project $file) -Destination (Join-Path $fixture $file)}
    $router=@'
<?php
if(parse_url($_SERVER['REQUEST_URI'],PHP_URL_PATH)==='/assets/config.example.js'){header('Content-Type: text/javascript');echo "window.QSL_CONFIG={product: 'postmark',apiBase: '/api'};";exit;}
header('Content-Type: application/json');echo json_encode(['gd'=>extension_loaded('gd'),'sodium'=>extension_loaded('sodium'),'openssl'=>is_file(getenv('OPENSSL_CONF')),'document_root'=>realpath($_SERVER['DOCUMENT_ROOT'])]);
'@
    [IO.File]::WriteAllText((Join-Path $fixture 'dev-router.php'),$router,[Text.UTF8Encoding]::new($false))
    $occupied=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0);$occupied.Start();$port=$occupied.LocalEndpoint.Port
    $stateFile=Join-Path $fixture "backend/.local-services-$port.json"
    $lockFile=Join-Path $fixture "backend/.local-services-$port.lock"
    $probe=Call-Launcher 'start'
    Check (!$probe.data.ok -and $probe.data.messages -contains 'LOCAL_PORT_IN_USE_BY_OTHER_PROCESS') 'occupied port rejected before starting a PHP server'
    Check (!(Test-Path -LiteralPath $stateFile)) 'occupied port not claimed'
    $occupied.Stop();$occupied=$null
    $guard=[IO.File]::Open($lockFile,[IO.FileMode]::OpenOrCreate,[IO.FileAccess]::ReadWrite,[IO.FileShare]::None)
    $probe=Call-Launcher 'start'
    Check (!$probe.data.ok -and $probe.data.messages -contains 'LOCAL_LAUNCHER_BUSY') 'simultaneous launcher excluded'
    $guard.Dispose();$guard=$null
    $probe=Call-Launcher 'start' @('-OpenSslConfig',(Join-Path $fixture 'missing.cnf'))
    Check (!$probe.data.ok -and $probe.data.messages -contains 'LOCAL_OPENSSL_CONFIG_MISSING') 'missing OpenSSL rejected'
    $probe=Call-Launcher 'start'
    Check ($probe.data.ok) 'PHP starts in path with spaces, ampersand, parentheses and Unicode'
    $owned=Get-CimInstance Win32_Process -Filter "ProcessId=$($probe.data.services[0].pid)"
    Check ($probe.data.services[0].managed) 'created process is owned'
    $runtime=Invoke-RestMethod -Uri "http://127.0.0.1:$port/runtime" -TimeoutSec 5
    Check ($runtime.gd -and $runtime.sodium -and $runtime.openssl) 'server loads GD, sodium and OpenSSL configuration'
    Check ($runtime.document_root -ieq (Join-Path $fixture 'public')) 'server exposes only public document root'
    $listener=@(Get-NetTCPConnection -State Listen|Where-Object LocalPort -eq $port)
    Check ($listener.Count -eq 1 -and $listener[0].LocalAddress -eq '127.0.0.1') 'loopback-only listener'
    $again=Call-Launcher 'start'
    Check ($again.data.ok -and $again.data.services[0].pid -eq $owned.ProcessId) 'repeat start reuses same PID'
    $status=Call-Launcher 'status'
    Check ($status.data.ok -and $status.data.services[0].managed) 'status recognizes owned process'
    $saved=Get-Content -LiteralPath $stateFile -Raw -Encoding UTF8
    $modified=$saved|ConvertFrom-Json;$modified.services.php.command_hash='INVALID'
    [IO.File]::WriteAllText($stateFile,($modified|ConvertTo-Json -Depth 5),[Text.UTF8Encoding]::new($false))
    $stale=Call-Launcher 'stop'
    Check ($stale.data.ok -and !$stale.data.services[0].managed -and $stale.data.services[0].pid -eq $owned.ProcessId) 'stale process identity never stopped'
    $external=Call-Launcher 'stop'
    Check ($external.data.ok -and $external.data.services[0].state -eq 'running') 'unmanaged process never stopped'
    [IO.File]::WriteAllText($stateFile,$saved,[Text.UTF8Encoding]::new($false))
    $stopped=Call-Launcher 'stop'
    Check ($stopped.data.ok -and $stopped.data.services[0].state -eq 'stopped') 'owned server stopped'
    $owned=$null
    $stoppedAgain=Call-Launcher 'stop'
    Check ($stoppedAgain.data.ok) 'repeat stop is harmless'
    $status=Call-Launcher 'status'
    Check (!$status.data.ok -and $status.data.services[0].state -eq 'stopped') 'status reports stopped service'
    $scanDir=Join-Path $fixture 'php-ini';New-Item -ItemType Directory -Path $scanDir | Out-Null
    [IO.File]::WriteAllText((Join-Path $scanDir 'extensions.ini'),"extension=gd`nextension=sodium`n",[Text.UTF8Encoding]::new($false));$env:PHP_INI_SCAN_DIR=$scanDir
    $fresh=Call-Launcher 'start'
    Check ($fresh.data.ok -and $fresh.data.services[0].managed) 'server can be restarted after clean stop'
    $owned=Get-CimInstance Win32_Process -Filter "ProcessId=$($fresh.data.services[0].pid)"
    Check (!$owned.CommandLine.Contains('extension=gd') -and !$owned.CommandLine.Contains('extension=sodium')) 'already enabled extensions are not loaded twice'
    $runtime=Invoke-RestMethod -Uri "http://127.0.0.1:$port/runtime" -TimeoutSec 5
    Check ($runtime.gd -and $runtime.sodium) 'inherited extension configuration works'
    $null=Call-Launcher 'stop';$owned=$null
    Write-Output "PASS: $checks local launcher lifecycle checks; isolated temporary project and ephemeral loopback port. Existing MySQL/PHP untouched."
}finally{
    $env:PHP_INI_SCAN_DIR=$oldScanDir
    if($guard){$guard.Dispose()};if($occupied){$occupied.Stop()}
    # Also clean a server if a test assertion failed immediately after startup.
    foreach($current in @(Get-CimInstance Win32_Process -Filter "Name='php.exe'")){
        if($current.ExecutablePath -ieq 'D:\xampp\php\php.exe' -and $current.CommandLine -and $current.CommandLine.Contains($fixture)){
            $handle=Get-Process -Id $current.ProcessId;Stop-Process -Id $current.ProcessId;$null=$handle.WaitForExit(5000)
        }
    }
    $resolved=[IO.Path]::GetFullPath($fixture);$tempRoot=[IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')+'\'
    if($resolved.StartsWith($tempRoot,[StringComparison]::OrdinalIgnoreCase) -and (Split-Path $resolved -Leaf).StartsWith('postmark-launcher-') -and (Test-Path -LiteralPath $resolved)){Remove-Item -LiteralPath $resolved -Recurse -Force}
}
