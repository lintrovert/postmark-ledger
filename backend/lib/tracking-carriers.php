<?php
declare(strict_types=1);

function tracking_carriers(): array {
    return [
        'china-post'=>['中国邮政',3011,'china-post','youzhengguonei'],
        'sf'=>['顺丰速运',100012,'sf-express','shunfeng'],
        'yto'=>['圆通速递',190157,'yto','yuantong'],
        'zto'=>['中通快递',190455,'zto','zhongtong'],
        'ups'=>['UPS',100002,'ups','ups'],
        'fedex'=>['FedEx',100003,'fedex','fedex']
    ];
}

function tracking_plain(string $carrier,string $number,string $prefixes): bool {
    if ($carrier!=='china-post') return false;
    if ($number==='') return true;
    if (!preg_match('/^[0-9]{13}$/D',$number)) return false;
    foreach (explode(',',$prefixes) as $prefix) {
        if ($prefix!=='' && str_starts_with($number,$prefix)) return true;
    }
    return false;
}
