<?php
declare(strict_types=1);

function website_origin(mixed $value): string {
    $origin=is_string($value) ? rtrim(trim($value),'/') : '';
    $url=parse_url($origin);
    if (strlen($origin)>255 || !filter_var($origin,FILTER_VALIDATE_URL) || empty($url['host'])
        || isset($url['user']) || isset($url['pass']) || isset($url['path']) || isset($url['query']) || isset($url['fragment'])
        || ($url['scheme']!=='https' && !($url['scheme']==='http' && in_array($url['host'],['localhost','127.0.0.1','[::1]'],true)))) {
        throw new InvalidArgumentException('请填写完整的网站地址。公网地址须使用 HTTPS，本机地址可以使用 HTTP。');
    }
    return $origin;
}
function website_url(): string {
    return website_origin(platform_db()->query('SELECT site_url FROM qsl_platform_settings WHERE id=1')->fetchColumn() ?: 'http://127.0.0.1:8090');
}
function website_mail_link(string $page,array $fields): string {
    return website_url().'/'.$page.'#'.http_build_query($fields,'','&',PHP_QUERY_RFC3986);
}
