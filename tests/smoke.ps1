param([string]$BaseUrl = 'http://127.0.0.1:8090', [string]$AdminToken = '')
$ErrorActionPreference = 'Stop'
$api = "$BaseUrl/backend/api"
$headers = @{}
if ($AdminToken) { $headers['X-Admin-Token'] = $AdminToken }
function Assert($condition, $message) {
    if (-not $condition) { throw $message }
}
function Send($path, $method = 'GET', $body = $null, $public = $false) {
    $args = @{ Uri = "$api/$path"; Method = $method }
    if (-not $public) { $args.Headers = $headers }
    if ($null -ne $body) {
        $args.ContentType = 'application/json; charset=utf-8'
        $args.Body = [Text.Encoding]::UTF8.GetBytes(($body | ConvertTo-Json))
    }
    (Invoke-RestMethod @args).data
}
$id = $null
try {
    $name = 'TEST' + [guid]::NewGuid().ToString('N').Substring(0,8)
    $card = Send 'cards.php' 'POST' @{ call_sign=$name; sent_date='2026-10-29'; address="Test address $([char]0x9999)$([char]0x6E2F)"; return_address='Return address' }
    $id = $card.id
    Assert ($id -and $card.record_no -and $card.public_token.Length -eq 32) 'Missing generated identifiers'
    $publicPath = "public.php?token=$($card.public_token)"
    $public = Send $publicPath 'GET' $null $true
    Assert (-not ($public.PSObject.Properties.Name -contains 'address')) 'Private address exposed'
    Assert (-not ($public.PSObject.Properties.Name -contains 'return_address')) 'Owner address exposed before confirmation'
    $confirmed = Send $publicPath 'POST' @{} $true
    Assert ($confirmed.return_address -eq 'Return address') 'Override missing after confirmation'
    Assert ((Send $publicPath 'GET' $null $true).return_address -eq 'Return address') 'Owner address missing on revisit'
    $read = Send "cards.php?id=$id"
    Assert ($read.status -eq 'received' -and $read.received_date -match '^\d{4}-\d{2}-\d{2}$' -and $read.visitor_message -eq '') 'Empty confirmation failed'
    $firstDate = $read.received_date
    Assert ([int]$read.incoming_card_received -eq 0) 'Incoming card switch should default off'
    $read.incoming_card_received = $true
    $null = Send "cards.php?id=$id" 'PUT' $read
    $hidden = Send $publicPath 'GET' $null $true
    Assert ($hidden.incoming_card_received -and -not ($hidden.PSObject.Properties.Name -contains 'return_address')) 'Received incoming card still exposes return address'
    $hidden = Send $publicPath 'POST' @{incoming_card_received=$false} $true
    Assert ($hidden.incoming_card_received -and -not ($hidden.PSObject.Properties.Name -contains 'return_address')) 'Visitor changed incoming card flag'
    $read.PSObject.Properties.Remove('incoming_card_received')
    $null = Send "cards.php?id=$id" 'PUT' $read
    $read = Send "cards.php?id=$id"
    Assert ([int]$read.incoming_card_received -eq 1 -and $read.return_address -eq 'Return address') 'Omitted switch or incoming receipt erased stored state'
    $read.incoming_card_received = 'invalid'
    $status = 200
    try { $null = Send "cards.php?id=$id" 'PUT' $read }
    catch { $status = [int]$_.Exception.Response.StatusCode }
    Assert ($status -eq 422) 'Invalid switch value accepted'
    $read.incoming_card_received = $false
    $null = Send "cards.php?id=$id" 'PUT' $read
    Assert ((Send $publicPath 'GET' $null $true).return_address -eq 'Return address') 'Switch off did not restore address'
    $reply = @{received_date='1999-01-01';return_address='Untrusted address';visitor_message='73!'}
    $null = Send $publicPath 'POST' $reply $true
    $read = Send "cards.php?id=$id"
    Assert ($read.status -eq 'received' -and $read.visitor_message -eq '73!' -and $read.address -eq $card.address) 'Confirmation roundtrip failed'
    Assert ($read.received_date -eq $firstDate -and $read.return_address -eq 'Return address') 'Visitor changed protected date or address'
    $null = Send $publicPath 'POST' @{visitor_message=''} $true
    $read = Send "cards.php?id=$id"
    Assert ($read.visitor_message -eq '73!' -and $read.return_address -eq 'Return address') 'Repeat confirmation erased content'
    foreach ($invalid in @(@{bad='value'}, ('x' * 8001))) {
        $status = 200
        try { $null = Send $publicPath 'POST' @{visitor_message=$invalid} $true }
        catch { $status = [int]$_.Exception.Response.StatusCode }
        Assert ($status -eq 422) 'Invalid message accepted'
    }
    $read.call_sign = $name + '/P'
    $updated = Send "cards.php?id=$id" 'PUT' $read
    Assert ($updated.call_sign -eq $read.call_sign) 'Edit failed'
    $found = @(Send "cards.php?keyword=$name&status=received")
    Assert ($found.Count -eq 1 -and $found[0].id -eq $id) 'Search failed'
    $updated.received_date = '2026-10-29'
    $null = Send "cards.php?id=$id" 'PUT' $updated
    $null = Send $publicPath 'POST' @{} $true
    $read = Send "cards.php?id=$id"
    Assert ($read.received_date -eq '2026-10-29') 'Repeated confirmation replaced existing date'
    Write-Output 'PASS: create, privacy, receipt confirmation, incoming card switch, hidden/restored return address, protected state, validation, edit, search'
} finally {
    if ($id) {
        $deleted = Send "cards.php?id=$id" 'DELETE'
        Assert $deleted.deleted 'Test cleanup failed'
        Write-Output 'PASS: delete (test record cleaned up)'
    }
}
