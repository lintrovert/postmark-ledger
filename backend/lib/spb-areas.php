<?php
declare(strict_types=1);
if (is_file(__DIR__.'/demo-access.php')) require_once __DIR__.'/demo-access.php';

function spb_scopes(): array {
    if (function_exists('postmark_demo_user') && postmark_demo_user($GLOBALS['platform_tenant']??null)) {
        return ['all'=>'全国']+array_map(static fn($area)=>$area['name'],postmark_demo_areas());
    }
    return ['all'=>'全国','110000'=>'北京','120000'=>'天津','130000'=>'河北','140000'=>'山西','150000'=>'内蒙古',
        '210000'=>'辽宁','220000'=>'吉林','230000'=>'黑龙江','310000'=>'上海','320000'=>'江苏','330000'=>'浙江','340000'=>'安徽',
        '350000'=>'福建','360000'=>'江西','370000'=>'山东','410000'=>'河南','420000'=>'湖北','430000'=>'湖南','440000'=>'广东',
        '450000'=>'广西','460000'=>'海南','500000'=>'重庆','510000'=>'四川','520000'=>'贵州','530000'=>'云南','540000'=>'西藏',
        '610000'=>'陕西','620000'=>'甘肃','630000'=>'青海','640000'=>'宁夏','650000'=>'新疆'];
}

function spb_areas(): array {
    if (function_exists('postmark_demo_user') && postmark_demo_user($GLOBALS['platform_tenant']??null)) return postmark_demo_areas();
    static $areas;
    return $areas ??= json_decode(file_get_contents(__DIR__.'/../data/spb-areas.json'),true,512,JSON_THROW_ON_ERROR);
}

function spb_area(string $scope): array {
    if (isset(spb_scopes()[$scope])) {
        return ['label'=>spb_scopes()[$scope],'filter'=>null,'parents'=>[]];
    }
    if (!preg_match('/^(?:c:(\d{6})|d:(\d{6}):(\d{6}))$/D',$scope,$m)) throw new InvalidArgumentException('地区无效。');
    $cityId=$m[1] ?: $m[2];
    $provinceId=substr($cityId,0,2).'0000';
    $province=spb_areas()[$provinceId]??null;
    $city=$province['cities'][$cityId]??null;
    if (!$city) throw new InvalidArgumentException('所选城市无效。');
    $districts=[];
    $parents=[$provinceId];
    if (isset($m[3])) {
        if (!isset($city['districts'][$m[3]])) throw new InvalidArgumentException('区县不属于所选城市。');
        $districts=(array)$city['districts'][$m[3]];
        $parents[]='c:'.$cityId;
    }
    $municipal=in_array($provinceId,['110000','120000','310000','500000'],true);
    $label=implode(' / ',array_unique(array_filter([$province['name'],$city['name'],$districts[0]??''])));
    return ['label'=>$label,'parents'=>$parents,
        'filter'=>['province'=>$province['name'],'cities'=>array_merge([$city['name']],$city['aliases']??[]),'districts'=>$districts,'municipal'=>$municipal]];
}

// Stored regions concatenate the official location fields, omitting repeated names.
function spb_search_regions(string $scope): array {
    if ($scope==='all') return [];
    $area=spb_area($scope);
    $filter=$area['filter'];
    if (!$filter) return [spb_areas()[$scope]['name']];
    $province=$filter['province'];
    $cities=$filter['cities'];
    if ($filter['municipal']) {
        if (!$filter['districts']) return [$province];
        $cities=[$province,'市辖区','县'];
    }
    $locations=[];
    foreach ($cities as $city) {
        foreach ($filter['districts'] ?: [''] as $district) {
            $locations[]=implode('',array_unique(array_filter([$province,$city,$district])));
        }
    }
    foreach (['省直辖县级行政区划','自治区直辖县级行政区划'] as $group) {
        foreach ($filter['districts'] ? array_intersect($filter['districts'],$cities) : $cities as $city) {
            $locations[]=$province.$group.$city;
        }
    }
    return array_values(array_unique($locations));
}
