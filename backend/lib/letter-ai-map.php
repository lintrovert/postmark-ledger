<?php
declare(strict_types=1);
require_once __DIR__.'/postmark-amap.php';

function letter_ai_map_office(array $row): bool {
    $name=$row['name'];
    if (preg_match('/暂停营业|暂停服务|暂停办理|暂不营业|停业|歇业|关停|已关闭|永久关闭|已搬迁|已撤销|已撤并|装修中/u',$name)) return false;
    if (!preg_match('/邮政|邮局|邮所/u',$name)
        || preg_match('/银行|储蓄|ATM|快递|速递|物流|停车场|公交站|地铁站|客服|服务中心|报刊亭|投递|邮筒|邮箱|自提|代收|邮乐购|分拣|揽投|营业部|宿舍|家属院/ui',$name)) return false;
    if (isset($row['distance_m'])) {
        if (!preg_match('/邮局|邮政局|支局|邮政所|邮所|营业所|营业厅|邮政服务站/u',$name)) return false;
        if (!empty($row['typecode']) && !str_starts_with($row['typecode'],'0704')) return false;
    }
    return true;
}

// 只信任高德本轮返回的地标及其坐标。重名时用户选择地点 ID，不接受外部坐标。
function letter_ai_map_lookup(string $keyword, string $region, bool $nearby, string $choice, ?callable $search, ?callable $around): array {
    if (!$nearby && !preg_match('/邮政|邮局|支局|邮所/u',$keyword)) $keyword.=' 邮局';
    if ($keyword==='' || mb_strlen($keyword)>80 || mb_strlen($region)>50
        || !preg_match('/^[\p{Han}A-Za-z0-9 ()（）·-]+$/uD',$keyword.$region)
        || preg_match('/\d{7}|电话|手机|微信|收件人|寄回/u',$keyword.$region)) {
        throw new InvalidArgumentException('高德补查请只填写地名、网点或地标，关键词最多 80 字，地区最多 50 字。');
    }
    if ($nearby && $region==='') throw new InvalidArgumentException('请填写地标所在城市，再查询附近邮局。');
    $key=$GLOBALS['platform_root_config']['maps']['amap_key']??'';
    $rows=$search ? $search($keyword,$region) : postmark_amap_search($keyword,$region,$key);
    if (!$nearby) return ['rows'=>array_filter($rows,'letter_ai_map_office'),'landmarks'=>[],'center'=>''];

    [$places]=spb_keyword_parts($region);
    $points=$exact=[];
    foreach ($rows as $row) {
        if (empty($row['id']) || empty($row['location']) || !str_contains($row['name'],$keyword)) continue;
        foreach ($places as $place) if (!str_contains($row['region'],$place)) continue 2;
        $points[$row['id']]=$row;
        if ($row['name']===$keyword) $exact[$row['id']]=$row;
    }
    if (!$points) throw new InvalidArgumentException('高德未能定位该地标，请核对城市和地标名称。');
    $points=$exact ?: $points;
    $center=$points[$choice]??null;
    if ($choice==='' && count($exact)===1) $center=reset($exact);
    if (!$center) {
        $options=[];
        foreach ($points as $row) $options[]=array_intersect_key($row,array_flip(['id','name','address','region']));
        return ['rows'=>[],'landmarks'=>$options,'center'=>''];
    }
    $rows=$around ? $around($center['location']) : postmark_amap_around($center['location'],$key);
    $rows=array_filter($rows,static fn($row)=>isset($row['distance_m']) && $row['distance_m']>=0
        && $row['distance_m']<=POSTMARK_AMAP_RADIUS && letter_ai_map_office($row));
    usort($rows,static fn($a,$b)=>$a['distance_m']<=>$b['distance_m']);
    return ['rows'=>array_slice($rows,0,10),'landmarks'=>[],'center'=>$center['name']];
}

// 仅在同区且网点名称唯一时采用名录地址和邮编，不把行政区通用邮编当成网点邮编。
function letter_ai_match_branch(array $poi,string $directory): ?array {
    $name=trim(preg_replace('/^中国邮政[（(]?|[)）]$/u','',$poi['name']));
    if ($name==='' || $poi['region']==='') return null;
    try {
        $catalog=spb_catalog_search(['query'=>$name],$directory);
    } catch (RuntimeException|InvalidArgumentException $e) {
        return null;
    }
    if ($catalog['has_more']) return null;
    $matches=[];
    foreach ($catalog['rows'] as $row) {
        $region=preg_replace('/\s+/u','',$row['region']);
        if ($row['name']===$name && $row['address']!=='' && $region===preg_replace('/\s+/u','',$poi['region'])) $matches[]=$row;
    }
    return count($matches)===1 ? $matches[0] : null;
}
