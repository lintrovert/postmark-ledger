<?php
declare(strict_types=1);
function validate_map_settings(array $data): array
{
    $type = $data['map_type'] ?? '';
    $url = $data['tile_url'] ?? '';
    $attribution = $data['attribution'] ?? '';
    if (!in_array($type, ['xyz', 'tianditu_c', 'tianditu_w'], true) || !is_string($url) || strlen($url) > 2048 || !is_string($attribution) || strlen($attribution) > 180) {
        throw new InvalidArgumentException('地图设置格式不正确。');
    }
    $url = preg_replace('/^http:\/\//i', 'https://', trim($url));
    $parts = parse_url($url);
    if (!$parts || ($parts['scheme'] ?? '') !== 'https' || empty($parts['host']) || isset($parts['user']) || isset($parts['pass']) || isset($parts['fragment']) || preg_match('/[\s<>"\x00-\x1F]/', $url)) {
        throw new InvalidArgumentException('地图地址必须是有效的 HTTPS 瓦片服务地址。');
    }
    if ($type === 'xyz') {
        foreach (['{z}', '{x}', '{y}'] as $part) { if (strpos($url, $part) === false) { throw new InvalidArgumentException('XYZ 地址需包含 {z}、{x}、{y}。'); } }
        preg_match_all('/\{([^}]+)\}/', $url, $matches);
        foreach ($matches[1] as $part) { if (!in_array($part, ['s', 'z', 'x', 'y', 'r'], true)) { throw new InvalidArgumentException('XYZ 地址包含不支持的占位符。'); } }
    } else {
        $suffix = $type === 'tianditu_c' ? 'c' : 'w';
        if (!preg_match('/^t[0-7]\.tianditu\.gov\.cn$/iD', $parts['host']) || !preg_match('~^/(img|vec|ter)_' . $suffix . '/wmts$~iD', $parts['path'] ?? '')) {
            throw new InvalidArgumentException('天地图地址和选择的坐标系不一致。');
        }
        parse_str($parts['query'] ?? '', $params);
        if (!isset($params['tk']) || !is_string($params['tk']) || !preg_match('/^[a-zA-Z0-9]+$/D', $params['tk'])) { throw new InvalidArgumentException('天地图地址缺少有效 tk。'); }
    }
    $labels = $data['show_labels'] ?? false;
    if (!in_array($labels, [false, true, 0, 1, '0', '1'], true)) { throw new InvalidArgumentException('注记开关无效。'); }
    return ['map_type' => $type, 'tile_url' => $url, 'attribution' => trim($attribution), 'show_labels' => (int) $labels];
}
