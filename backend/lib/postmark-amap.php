<?php
declare(strict_types=1);

require_once __DIR__.'/postmark-postcodes.php';

function postmark_amap_results(array $data, bool $nearby=false): array {
    if (($data['status'] ?? '') !== '1' || !is_array($data['pois'] ?? null)) {
        $code = (string)($data['infocode'] ?? '');
        $reason = match ($code) {
            '10001','10002','10005','10007','10009','10012' => '请核对 Web 服务 Key 的类型、授权和限制。',
            '10003','10004','10010','10016','10019','10020','10021','10029','10044' => '请稍后再试或核对服务配额。',
            default => '请稍后再试。'
        };
        throw new RuntimeException('高德地点查询不可用'.(preg_match('/^\d{5}$/D',$code) ? '（'.$code.'）' : '').'。'.$reason);
    }
    $rows = [];
    foreach ($data['pois'] as $poi) {
        if (!is_array($poi)) continue;
        $text = static fn(string $key): string => is_string($poi[$key] ?? null) ? trim($poi[$key]) : '';
        $name = $text('name');
        if ($name === '') continue;
        $parts = array_unique(array_filter([$text('pname'), $text('cityname'), $text('adname')]));
        $street = $text('address');
        $remainder = $street;
        foreach ($parts as $part) {
            if (str_starts_with($remainder, $part)) $remainder = ltrim(substr($remainder, strlen($part)));
        }
        $address = $street === '' ? '' : implode('', $parts).$remainder;
        $location = $text('location');
        if (!preg_match('/^(-?\d{1,3}(?:\.\d+)?),(-?\d{1,2}(?:\.\d+)?)$/D', $location, $m)
            || abs((float)$m[1]) > 180 || abs((float)$m[2]) > 90) $location = '';
        $postal = postmark_office_postcode($text('postcode'), $text('adcode'), $text('pname'), $text('cityname'), $text('adname'));
        $row = ['id'=>$text('id'), 'name'=>$name, 'region'=>implode('', $parts), 'address'=>$address,
            'location'=>$location] + $postal;
        if ($nearby) {
            $meters=$poi['distance']??null;
            if (!is_numeric($meters) || $meters<0 || $meters>POSTMARK_AMAP_RADIUS) continue;
            $row['distance_m']=(int)round((float)$meters);
            $row['typecode']=$text('typecode');
        }
        $rows[]=$row;
    }
    return $rows;
}

function postmark_amap_search(string $keyword, string $city, #[SensitiveParameter] string $key): array {
    if ($keyword === '' || mb_strlen($keyword) > 80 || mb_strlen($city) > 50) {
        throw new InvalidArgumentException('请输入 1 至 80 个字符的邮局名称，城市最多 50 个字符。');
    }
    $params = ['keywords'=>$keyword,'offset'=>15];
    if ($city !== '') { $params['city']=$city; $params['citylimit']='true'; }
    return postmark_amap_request($params,$key,false);
}

const POSTMARK_AMAP_RADIUS = 3000;

function postmark_amap_around(string $location, #[SensitiveParameter] string $key): array {
    if (!preg_match('/^(-?\d{1,3}(?:\.\d+)?),(-?\d{1,2}(?:\.\d+)?)$/D',$location,$parts)
        || abs((float)$parts[1])>180 || abs((float)$parts[2])>90) {
        throw new InvalidArgumentException('地标坐标无效，请换用更具体的地标。');
    }
    return postmark_amap_request(['location'=>sprintf('%.6F,%.6F',(float)$parts[1],(float)$parts[2]),
        'keywords'=>'邮局','radius'=>POSTMARK_AMAP_RADIUS,'sortrule'=>'distance','offset'=>20],$key,true);
}

function postmark_amap_request(array $params, #[SensitiveParameter] string $key, bool $nearby): array {
    if ($key === '') throw new RuntimeException('本站尚未配置高德 Web 服务 Key，可手动填写。');
    $params+=['extensions'=>'all','page'=>1,'output'=>'JSON','key'=>$key];
    $endpoint=$nearby?'around':'text';
    $request = curl_init('https://restapi.amap.com/v3/place/'.$endpoint.'?'.http_build_query($params, '', '&', PHP_QUERY_RFC3986));
    curl_setopt_array($request, [CURLOPT_RETURNTRANSFER=>true, CURLOPT_FOLLOWLOCATION=>false,
        CURLOPT_PROTOCOLS=>CURLPROTO_HTTPS, CURLOPT_CONNECTTIMEOUT=>4, CURLOPT_TIMEOUT=>9]);
    $raw = curl_exec($request);
    $http = curl_getinfo($request, CURLINFO_RESPONSE_CODE);
    if (!is_string($raw) || $http !== 200) throw new RuntimeException('暂时无法连接高德地图，可稍后重试或手动填写。');
    $payload = json_decode($raw, true);
    if (!is_array($payload)) throw new RuntimeException('高德地图返回了无法读取的数据，请稍后重试。');
    return postmark_amap_results($payload,$nearby);
}
