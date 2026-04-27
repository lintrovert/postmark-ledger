<?php
declare(strict_types=1);

function postmark_postcode_regions(): array {
    static $regions;
    if ($regions === null) {
        $file = __DIR__.'/../data/postcodes/regions.json';
        $regions = is_readable($file) ? json_decode(file_get_contents($file), true) : [];
    }
    return $regions ?? [];
}

function postmark_region_result(array $region): array {
    [, $city, $district, $postal] = $region;
    return ['postal_code'=>$postal, 'postal_source'=>$district === '' ? 'city' : 'district', 'postal_area'=>$district ?: $city];
}

function postmark_address_postcode(string $address): array {
    $address = preg_replace('/\s+/u', '', trim($address));
    $empty = ['postal_code'=>'', 'postal_source'=>'', 'postal_area'=>''];
    if (!$address) return $empty;
    $best = 0;
    $matches = [];
    foreach (postmark_postcode_regions() as $code => $region) {
        [$province, $city, $district] = $region;
        $area = $district ?: $city;
        $prefixes = [$area, $province.$area];
        if ($district !== '' && $district !== $city) {
            $prefixes[] = $city.$district;
            if ($province !== $city) $prefixes[] = $province.$city.$district;
        }
        foreach ($prefixes as $prefix) {
            $length = strlen($prefix);
            if (!$length || $length < $best || !str_starts_with($address, $prefix)) continue;
            if ($length > $best) $matches = [];
            $best = $length;
            $matches[$code] = $region;
        }
    }
    return count($matches) === 1 ? postmark_region_result(reset($matches)) : $empty;
}

function postmark_office_postcode(string $postal, string $code, string $province, string $city, string $district): array {
    if (preg_match('/^(?!000000)[0-9]{6}$/D', $postal)) {
        return ['postal_code'=>$postal, 'postal_source'=>'office', 'postal_area'=>''];
    }
    $region = postmark_postcode_regions()[$code] ?? null;
    if ($region && (!$province || $region[0] === $province) && (!$city || $region[1] === $city)
        && (!$district || $region[2] === $district)) return postmark_region_result($region);
    return postmark_address_postcode(implode('', array_unique(array_filter([$province, $city, $district]))));
}
