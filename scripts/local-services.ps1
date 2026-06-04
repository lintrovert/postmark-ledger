[CmdletBinding()]
param(
    [ValidateSet('start','stop','status','restart-tracking')][string]$Action = 'status',
    [ValidateRange(1024,65535)][int]$Port = 8090,
    [switch]$WebOnly,
    [switch]$Json,
    [string]$PhpPath = 'D:\xampp\php\php.exe',
    [string]$MysqlPath = 'D:\xampp\mysql\bin\mysqld.exe',
    [string]$MysqlConfig = 'D:\xampp\mysql\bin\my.ini',
    [string]$OpenSslConfig = 'D:\xampp\apache\conf\openssl.cnf'
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$projectRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$statePath = Join-Path $projectRoot "backend/.local-services-$Port.json"
$lockPath = Join-Path $projectRoot "backend/.local-services-$Port.lock"
$state = @{}
$lease = $null
$result = [ordered]@{ action=$Action; ok=$true; url="http://127.0.0.1:$Port/letters"; services=@(); messages=@() }
$oldOpenSsl = $env:OPENSSL_CONF

function Get-Listener([int]$ListenPort) {
    # Do not treat a failed inventory as an unused port.
    @(Get-NetTCPConnection -State Listen -ErrorAction Stop | Where-Object LocalPort -eq $ListenPort)
}
function Get-ServiceProcess([int]$ProcessId) {
    Get-CimInstance Win32_Process -Filter "ProcessId=$ProcessId" -ErrorAction Stop
}
function Get-CommandHash([string]$Command) {
    $hash = [Security.Cryptography.SHA256]::Create()
    try { [BitConverter]::ToString($hash.ComputeHash([Text.Encoding]::UTF8.GetBytes($Command))).Replace('-','') }
    finally { $hash.Dispose() }
}
function Test-Identity($Record,$Process) {
    if($null -eq $Process -or !$Process.ExecutablePath -or !$Process.CommandLine){return $false}
    $recordedTime=$Record.created
    if($recordedTime -is [datetime]){$recordedTime=$recordedTime.ToUniversalTime().ToString('o')}
    return $Process.ProcessId -eq $Record.pid -and
        $Process.ExecutablePath -ieq $Record.executable -and
        $Process.CreationDate.ToUniversalTime().ToString('o') -eq $recordedTime -and
        (Get-CommandHash $Process.CommandLine) -eq $Record.command_hash
}
function Save-State {
    $temporary = "$statePath.tmp"
    [IO.File]::WriteAllText($temporary, (@{version=1;root=$projectRoot;services=$state}|ConvertTo-Json -Depth 5), [Text.UTF8Encoding]::new($false))
    Move-Item -LiteralPath $temporary -Destination $statePath -Force
}
function Invoke-Runtime([string]$Operation) {
    $runtimeArgs=@($script:phpArguments)+@((Join-Path $projectRoot 'backend/cli/local-runtime.php'),$Operation)
    if($Operation -eq 'shutdown'){$runtimeArgs+='--owned-process-confirmed'}
    $output=& $PhpPath @runtimeArgs 2>$null
    if($LASTEXITCODE -ne 0){
        try{$failure=($output -join "`n")|ConvertFrom-Json;throw [InvalidOperationException]::new($failure.code)}
        catch{if($_.Exception -is [InvalidOperationException]){throw};throw 'LOCAL_RUNTIME_FAILED'}
    }
    try{($output -join "`n")|ConvertFrom-Json}catch{throw 'LOCAL_RUNTIME_INVALID_RESPONSE'}
}
function Initialize-Runtime {
    if(!(Test-Path -LiteralPath $PhpPath -PathType Leaf)){throw 'LOCAL_PHP_NOT_FOUND'}
    if(!(Test-Path -LiteralPath $OpenSslConfig -PathType Leaf)){throw 'LOCAL_OPENSSL_CONFIG_MISSING'}
    $env:OPENSSL_CONF=$OpenSslConfig
    # Probe before adding extensions, including extensions inherited through PHP_INI_SCAN_DIR.
    $probe=& $PhpPath -r 'echo json_encode(get_loaded_extensions());' 2>$null
    if($LASTEXITCODE -ne 0){throw 'LOCAL_PHP_PROBE_FAILED'}
    try{$loaded=($probe -join "`n")|ConvertFrom-Json}catch{throw 'LOCAL_PHP_PROBE_FAILED'}
    $script:phpArguments=@()
    foreach($extension in @('gd','sodium')){if($loaded -notcontains $extension){$script:phpArguments+=@('-d',"extension=$extension")}}
    $null=Invoke-Runtime 'check'
}
function Assert-LocalListener($Listeners,[string]$Executable) {
    if(@($Listeners).Count -ne 1 -or $Listeners[0].LocalAddress -ne '127.0.0.1'){throw 'LOCAL_PORT_NOT_EXCLUSIVELY_LOOPBACK'}
    $process=Get-ServiceProcess $Listeners[0].OwningProcess
    if(!$process -or $process.ExecutablePath -ine $Executable){throw 'LOCAL_PORT_IN_USE_BY_OTHER_PROCESS'}
    $all=@(Get-NetTCPConnection -State Listen -ErrorAction Stop | Where-Object OwningProcess -eq $process.ProcessId)
    if(@($all|Where-Object {$_.LocalAddress -notin @('127.0.0.1','::1')}).Count){throw 'LOCAL_PROCESS_HAS_EXTERNAL_LISTENER'}
    return $process
}
function Test-Web {
    # Read a static application resource; this does not modify schema, accounts or mail settings.
    $request=[Net.HttpWebRequest]::Create("http://127.0.0.1:$Port/assets/config.example.js")
    $request.Proxy=$null;$request.Timeout=3000;$request.ReadWriteTimeout=3000;$request.AllowAutoRedirect=$false
    $response=$null;$reader=$null
    try{$response=$request.GetResponse();$reader=[IO.StreamReader]::new($response.GetResponseStream());$text=$reader.ReadToEnd();return $text.Contains("product: 'postmark'") -and $text.Contains("apiBase: '/api'")}
    catch{return $false}finally{if($reader){$reader.Dispose()};if($response){$response.Dispose()}}
}
function Start-Owned([string]$Kind,[string]$Executable,[string[]]$Arguments,[int]$ListenPort) {
    if($ListenPort -and @(Get-Listener $ListenPort).Count){throw 'LOCAL_PORT_CHANGED_DURING_START'}
    $out=Join-Path $projectRoot "backend/.local-$Kind-$Port.out.log"
    $err=Join-Path $projectRoot "backend/.local-$Kind-$Port.err.log"
    $inputFile=Join-Path $projectRoot "backend/.local-$Kind-$Port.stdin"
    [IO.File]::WriteAllText($inputFile,'')
    # Start-Process joins arguments on Windows; quote every argument and reject embedded quotes.
    foreach($argument in $Arguments){if($argument.Contains('"')){throw 'LOCAL_ARGUMENT_INVALID'}}
    $line=($Arguments|ForEach-Object {'"'+$_+'"'}) -join ' '
    $started=Start-Process -FilePath $Executable -ArgumentList $line -WorkingDirectory $projectRoot -WindowStyle Hidden -RedirectStandardInput $inputFile -RedirectStandardOutput $out -RedirectStandardError $err -PassThru
    $process=Get-ServiceProcess $started.Id
    if(!$process){throw 'LOCAL_SERVICE_EXITED'}
    $state[$Kind]=@{pid=[int]$process.ProcessId;created=$process.CreationDate.ToUniversalTime().ToString('o');executable=$process.ExecutablePath;command_hash=(Get-CommandHash $process.CommandLine);port=$ListenPort}
    Save-State
    if(!$ListenPort){return $process}
    for($attempt=0;$attempt -lt 50;$attempt++){
        $process=Get-ServiceProcess $started.Id
        if(!(Test-Identity $state[$Kind] $process)){throw 'LOCAL_SERVICE_EXITED'}
        $listeners=@(Get-Listener $ListenPort)
        if($listeners.Count){$actual=Assert-LocalListener $listeners $Executable;if($actual.ProcessId -ne $started.Id){throw 'LOCAL_PORT_CHANGED_DURING_START'};return $actual}
        Start-Sleep -Milliseconds 200
    }
    throw 'LOCAL_SERVICE_START_TIMEOUT'
}
function Get-WorkerScript([string]$Kind) {
    return (Join-Path $projectRoot 'backend\cli\sync-tracking.php')
}
function Read-Worker([string]$Kind) {
    $scriptPath=Get-WorkerScript $Kind
    $workers=@(Get-CimInstance Win32_Process -Filter "Name='php.exe'" | Where-Object {
        $_.CommandLine -and $_.CommandLine.Contains($scriptPath) -and $_.CommandLine.Contains('--watch')
    })
    if(!$workers.Count){return @{name=$Kind;state='stopped';managed=$false;port=0}}
    $owned=$state.ContainsKey($Kind) -and (Test-Identity $state[$Kind] $workers[0])
    return @{name=$Kind;state='running';managed=$owned;port=0;pid=$workers[0].ProcessId}
}
function Start-Worker([string]$Kind) {
    if((Read-Worker $Kind).state -eq 'running'){return}

        $arguments=@($script:phpArguments)
        $caBundle=Join-Path (Split-Path $OpenSslConfig -Parent) '..\bin\curl-ca-bundle.crt'
        if(Test-Path -LiteralPath $caBundle){$arguments+=@('-d',('curl.cainfo='+[IO.Path]::GetFullPath($caBundle)))}
        $arguments+=@((Get-WorkerScript $Kind),'--watch')
        $null=Start-Owned $Kind $PhpPath $arguments 0

}
function Read-Service([string]$Kind,[int]$ListenPort,[string]$Executable) {
    $listeners=@(Get-Listener $ListenPort)
    if(!$listeners.Count){return @{name=$Kind;state='stopped';port=$ListenPort;managed=$false}}
    $process=Assert-LocalListener $listeners $Executable
    $managed=$state.ContainsKey($Kind) -and (Test-Identity $state[$Kind] $process)
    return @{name=$Kind;state='running';port=$ListenPort;pid=[int]$process.ProcessId;managed=$managed}
}
function Stop-Owned([string]$Kind,[string]$Executable) {
    if(!$state.ContainsKey($Kind)){$result.messages+="$Kind is not managed by this launcher; left running.";return}
    $record=$state[$Kind];$process=Get-ServiceProcess $record.pid
    if(!(Test-Identity $record $process)){$state.Remove($Kind);Save-State;$result.messages+="$Kind ownership is stale; no process stopped.";return}
    if($record.executable -ine $Executable){throw 'LOCAL_OWNED_EXECUTABLE_MISMATCH'}
    $listeners=@(if($record.port){Get-Listener $record.port})
    if($listeners.Count){$actual=Assert-LocalListener $listeners $Executable;if($actual.ProcessId -ne $record.pid){throw 'LOCAL_OWNED_PORT_MISMATCH'}}
    if($Kind -eq 'mysql'){
        if(!$listeners.Count){throw 'LOCAL_DATABASE_NOT_READY_FOR_SHUTDOWN'}
        Initialize-Runtime
        $null=Invoke-Runtime 'shutdown'
    }else{Stop-Process -Id $record.pid -ErrorAction Stop}
    for($attempt=0;$attempt -lt 50;$attempt++){
        if(!(Test-Identity $record (Get-ServiceProcess $record.pid))){$state.Remove($Kind);Save-State;return}
        Start-Sleep -Milliseconds 200
    }
    throw 'LOCAL_SERVICE_STOP_TIMEOUT'
}
try {
    if($Port -ne 8090 -and !$WebOnly){throw 'LOCAL_CUSTOM_PORT_REQUIRES_WEB_ONLY'}
    $PhpPath=[IO.Path]::GetFullPath($PhpPath);$MysqlPath=[IO.Path]::GetFullPath($MysqlPath)
    try{$lease=[IO.File]::Open($lockPath,[IO.FileMode]::OpenOrCreate,[IO.FileAccess]::ReadWrite,[IO.FileShare]::None)}catch{throw 'LOCAL_LAUNCHER_BUSY'}
    if(Test-Path -LiteralPath $statePath){
        $saved=Get-Content -LiteralPath $statePath -Raw -Encoding UTF8|ConvertFrom-Json
        if($saved.version -ne 1 -or $saved.root -ine $projectRoot){throw 'LOCAL_STATE_INVALID'}
        foreach($property in $saved.services.PSObject.Properties){if($property.Name -notin @('php','mysql','tracking')){throw 'LOCAL_STATE_INVALID'};$state[$property.Name]=$property.Value}
    }
    if($Action -eq 'restart-tracking'){
        Initialize-Runtime
        if($Port -ne 8090 -or (Read-Service 'php' $Port $PhpPath).state -ne 'running' -or (Read-Service 'mysql' 3306 $MysqlPath).state -ne 'running'){throw 'LOCAL_TRACKING_REQUIRES_LOCAL_SERVICES'}
        $worker=Read-Worker 'tracking'
        if($worker.state -eq 'running' -and !$worker.managed){throw 'LOCAL_TRACKING_NOT_MANAGED'}
        if($worker.managed){Stop-Owned 'tracking' $PhpPath}
        Start-Worker 'tracking'
    }elseif($Action -eq 'stop'){
        if($Port -eq 8090 -and $state.ContainsKey('tracking')){Stop-Owned 'tracking' $PhpPath}
        Stop-Owned 'php' $PhpPath
        if(!$WebOnly){Stop-Owned 'mysql' $MysqlPath}
    }else{
        Initialize-Runtime
        if(!$WebOnly){
            $database=Read-Service 'mysql' 3306 $MysqlPath
            if($Action -eq 'start' -and $database.state -eq 'stopped'){
                if(@(Get-CimInstance Win32_Process -Filter "Name='mysqld.exe'" -ErrorAction Stop).Count){throw 'LOCAL_MYSQL_PROCESS_ALREADY_EXISTS'}
                if(!(Test-Path -LiteralPath $MysqlPath -PathType Leaf) -or !(Test-Path -LiteralPath $MysqlConfig -PathType Leaf)){throw 'LOCAL_MYSQL_FILES_MISSING'}
                $null=Start-Owned 'mysql' $MysqlPath @("--defaults-file=$MysqlConfig",'--standalone','--bind-address=127.0.0.1','--port=3306','--max-allowed-packet=16M') 3306
                $database=Read-Service 'mysql' 3306 $MysqlPath
            }
            if($database.state -eq 'running'){$null=Invoke-Runtime 'database'}
            elseif($Action -eq 'status'){$result.ok=$false}
        }
        $web=Read-Service 'php' $Port $PhpPath
        if($Action -eq 'start' -and $web.state -eq 'stopped'){
            $router=Join-Path $projectRoot 'dev-router.php'
            if(@(Get-CimInstance Win32_Process -Filter "Name='php.exe'" -ErrorAction Stop | Where-Object {$_.CommandLine -and $_.CommandLine.Contains("127.0.0.1:$Port")}).Count){throw 'LOCAL_PHP_PROCESS_ALREADY_EXISTS'}
            $argsForWeb=@($script:phpArguments)+@('-S',"127.0.0.1:$Port",'-t',(Join-Path $projectRoot 'public'),$router)
            $null=Start-Owned 'php' $PhpPath $argsForWeb $Port
            $web=Read-Service 'php' $Port $PhpPath
        }
        if($web.state -eq 'running' -and !(Test-Web)){throw 'LOCAL_WEB_PROJECT_CHECK_FAILED'}
        if($web.state -eq 'stopped'){$result.ok=$false}
        if($Action -eq 'start' -and $Port -eq 8090 -and $web.state -eq 'running'){Start-Worker 'tracking'}
    }
    $result.services+=Read-Service 'php' $Port $PhpPath
    if(!$WebOnly){$result.services+=Read-Service 'mysql' 3306 $MysqlPath}
    if($Port -eq 8090){$result.services+=Read-Worker 'tracking'}
}catch{
    $result.ok=$false;$code=$_.Exception.Message
    if($code -notmatch '^LOCAL_[A-Z_]+$'){$code='LOCAL_SERVICE_OPERATION_FAILED'}
    $result.messages+=$code
}finally{
    if($lease){$lease.Dispose()};$env:OPENSSL_CONF=$oldOpenSsl
}
if($Json){$result|ConvertTo-Json -Depth 5 -Compress}
else{
    Write-Host "Postmark local services: $Action"
    foreach($service in $result.services){
        $portText=if($service.port){", port $($service.port)"}else{''}
        Write-Host ("{0}: {1}{2}, launcher-owned: {3}" -f $service.name,$service.state,$portText,$service.managed)
    }
    foreach($message in $result.messages){Write-Host $message}
    if($result.ok -and $Action -ne 'stop'){Write-Host $result.url}
}
if(!$result.ok){exit 1}
