<?php
declare(strict_types=1);

function tracking_http(string $url,array $headers,?string $body): array {
    $handle=curl_init($url);
    $response='';
    curl_setopt_array($handle,[CURLOPT_HTTPHEADER=>$headers,CURLOPT_CONNECTTIMEOUT=>4,CURLOPT_TIMEOUT=>12,
        CURLOPT_WRITEFUNCTION=>static function($ch,string $chunk) use (&$response): int {
            if (strlen($response)+strlen($chunk)>2097152) return 0;
            $response.=$chunk;
            return strlen($chunk);
        }]);
    if ($body!==null) curl_setopt($handle,CURLOPT_POSTFIELDS,$body);
    $ok=curl_exec($handle);
    $status=curl_getinfo($handle,CURLINFO_RESPONSE_CODE);
    curl_close($handle);
    $data=json_decode($response,true);
    if ($status===401 || $status===403) throw new RuntimeException('credentials');
    if ($status===429) throw new RuntimeException('rate');
    if (!$ok) throw new RuntimeException('network');
    if ($status<200 || $status>=500 || !is_array($data)) throw new RuntimeException('TRACKING_SERVICE_UNAVAILABLE');
    return $data;
}
