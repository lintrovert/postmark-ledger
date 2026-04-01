<?php
declare(strict_types=1);
function appearance_settings(): array {
    return db()->query('SELECT copyright_text,icp_number,police_number,police_url FROM qsl_appearance_settings WHERE id=1')->fetch(PDO::FETCH_ASSOC) ?: ['copyright_text'=>'','icp_number'=>'','police_number'=>'','police_url'=>''];
}
function appearance_validate(array $input): array {
    $limits=['copyright_text'=>200,'icp_number'=>100,'police_number'=>100,'police_url'=>500];
    if(array_diff(array_keys($input),array_keys($limits)))throw new InvalidArgumentException('包含不可修改的页脚字段。');
    $out=[];
    foreach($limits as $key=>$limit){
        $value=$input[$key]??'';
        if(!is_string($value)||mb_strlen($value,'UTF-8')>$limit||preg_match('/[\x00-\x1F\x7F]/u',$value))throw new InvalidArgumentException('页脚字段格式或长度无效。');
        $out[$key]=trim($value);
    }
    if($out['police_url']!==''){
        $url=parse_url($out['police_url']);
        if(!filter_var($out['police_url'],FILTER_VALIDATE_URL)||($url['scheme']??'')!=='https'||!in_array(strtolower($url['host']??''),['beian.mps.gov.cn','www.beian.gov.cn'],true)||isset($url['user'])||isset($url['pass'])||isset($url['port']))throw new InvalidArgumentException('公安备案链接须为官方备案网站的 HTTPS 地址。');
    }
    return $out;
}
