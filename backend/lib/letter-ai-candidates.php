<?php
declare(strict_types=1);

require_once __DIR__.'/postmark-spb.php';
require_once __DIR__.'/postmark-office-book.php';
require_once __DIR__.'/postmark-amap.php';

// 仅使用调用者传入的当前账号连接。相似记录只提示单号，不读取联系人或寄回地址。
function letter_ai_similar_letter(PDO $pdo, array $candidates, array $items): ?string {
    $offices = $stamps = [];
    foreach ($candidates as $office) {
        $offices[$office['institution_name']][$office['address']] = true;
    }
    foreach ($items as $item) {
        if ($item['stamp_name'] !== '') $stamps[$item['stamp_name']][$item['name']] = true;
    }
    if (!$offices || !$stamps) return null;
    $placeholders = implode(',', array_fill(0, count($offices), '?'));
    $stmt = $pdo->prepare("SELECT l.letter_no,l.institution_name,l.address,l.requested_postmark,i.name,i.stamp_name
        FROM postmark_letters l LEFT JOIN postmark_pool_items i ON i.letter_id=l.id
        WHERE l.record_kind='postmark' AND l.returned_date IS NULL AND l.institution_name IN ($placeholders)
        ORDER BY l.id DESC LIMIT 200");
    $stmt->execute(array_keys($offices));
    while ($row = $stmt->fetch(PDO::FETCH_ASSOC)) {
        $addresses = $offices[trim($row['institution_name'])] ?? [];
        if ($row['address'] !== '' && !isset($addresses[trim($row['address'])])) continue;
        $stamp = trim($row['stamp_name'] ?: $row['requested_postmark']);
        if (isset($stamps[$stamp]) && (!$row['name'] || isset($stamps[$stamp][$row['name']]))) {
            return $row['letter_no'];
        }
    }
    return null;
}

// 高德只接收用户确认的地名和网点关键词。禁用外查时不构造请求。
function letter_ai_map_rows(string $keyword, string $region, ?callable $mapSearch): array {
    if (!preg_match('/邮政|邮局|支局|邮所/u', $keyword)) $keyword .= ' 邮局';
    if (mb_strlen($keyword) > 80 || mb_strlen($region) > 50
        || !preg_match('/^[\p{Han}A-Za-z0-9 ()（）·-]+$/uD', $keyword.$region)
        || preg_match('/\d{7}|电话|手机|微信|收件人|寄回/u', $keyword.$region)) {
        throw new InvalidArgumentException('高德补查请只填写地名、网点或地标，关键词最多 80 字，地区最多 50 字。');
    }
    $rows = $mapSearch ? $mapSearch($keyword, $region)
        : postmark_amap_search($keyword, $region, $GLOBALS['platform_root_config']['maps']['amap_key'] ?? '');
    return array_filter($rows, static fn($row) => preg_match('/邮政|邮局|邮所/u', $row['name'])
        && !preg_match('/银行|储蓄|ATM|快递|速递|物流|停车场|公交站/ui', $row['name']));
}

function letter_ai_candidates(PDO $pdo, array $draft, bool $useMap, ?string $directory=null, ?callable $mapSearch=null): array {
    $warnings = $candidates = $names = [];
    $region = trim($draft['region']);
    $keyword = trim($draft['keyword']);
    if ($draft['nearby']) $warnings[] = '地标匹配无法确认距离，请核对网点是否在附近。';
    if (preg_match('/之前|以前|上次|一起|合并|合寄|攒/u', $draft['return_request'])) {
        $warnings[] = '请核对需要一起寄回的物品及收件人，草稿不会自动合并历史记录。';
    }

    // 允许“滕王阁邮局”匹配“滕王阁邮政支局”，保留地区限制，避免全市随机推荐。
    $term = preg_replace('/^中国邮政(?:集团有限公司)?[（(]?|[)）]$/u', '', $keyword);
    $term = trim(preg_replace('/(?:附近(?:的)?|旁边(?:的)?)?(?:邮政支局|邮政所|邮政局|邮局|支局|邮所)?$/u', '', $term));
    if ($term === '' || $term === '邮政' || !preg_match('/[\p{L}\p{N}]/u', $term)) {
        $warnings[] = '请补充具体网点、地标、街道或邮编后查询。';
        return ['candidates'=>[], 'warnings'=>$warnings];
    }
    [$places] = spb_keyword_parts($region);
    $add = static function(array $row, string $source, string $detail='') use (&$candidates, &$names, &$warnings, $places) {
        $name = trim($row['name']);
        $address = trim($row['address']);
        if ($name === '') return;
        foreach ($places as $place) {
            if (!str_contains(($row['region'] ?? '') ?: $address, $place)) return;
        }
        $id = $name."\0".$address;
        $postal = trim($row['postal_code']);
        if (isset($candidates[$id])) {
            $existing = $candidates[$id]['postal_code'];
            if ($postal !== '' && $existing !== '' && $postal !== $existing) {
                $warnings[] = '同一网点的不同来源邮编不一致，请核对。';
            }
            return;
        }
        if (isset($names[$name])) $warnings[] = '存在重名网点，请根据详细地址区分。';
        if ($address === '') $warnings[] = '有候选网点缺少街道地址，请补充核实。';
        $names[$name] = true;
        $candidates[$id] = ['institution_name'=>$name,'address'=>$address,'postal_code'=>$postal,
            'source'=>$source,'detail'=>$detail];
    };

    $demo = postmark_demo_user($GLOBALS['platform_tenant'] ?? null);
    $directory ??= $demo ? POSTMARK_DEMO_DIRECTORY : SPB_DATABASE;
    try {
        $result = spb_catalog_search(['query'=>trim($region.' '.$term)], $directory);
        if (!$result['count']) $warnings[] = '本机名录暂无数据，可使用历史地址或手动查询。';
        if ($result['has_more']) $warnings[] = '名录匹配超过 10 条，请补充区县或更具体的关键词。';
        foreach ($result['rows'] as $row) {
            $add($row, '本机名录', $row['edited'] ? '本站修订' : $row['region']);
        }
    } catch (PDOException $e) {
        $warnings[] = '本机名录暂时无法读取，请稍后重试。';
    }
    try {
        // 地址簿按连续子串查询。地名和网点分开匹配，兼容“南昌滕王阁”这样的连写。
        [$terms] = spb_keyword_parts($term);
        $history = postmark_office_book($pdo, ['query'=>array_pop($terms)]);
        foreach ($history['rows'] as $row) {
            foreach ($terms as $part) {
                if (!str_contains($row['name'].' '.$row['address'].' '.$row['postal_code'], $part)) continue 2;
            }
            $add($row, '用过的邮局', '本账号历史地址，请核对是否仍有效');
        }
    } catch (PDOException $e) {
        $warnings[] = '本账号用过的邮局暂时无法查询。';
    }
    if ($useMap && !$demo) {
        try {
            $before = count($candidates);
            foreach (letter_ai_map_rows($keyword, $region, $mapSearch) as $row) {
                // 行政区通用邮编不代表具体网点的邮编。
                if (($row['postal_source'] ?? '') !== 'office') $row['postal_code'] = '';
                $add($row, '高德地图', '地图地点，请核实是否办理邮政业务');
            }
            if ($before === count($candidates)) $warnings[] = '高德未查到额外的匹配网点。';
        } catch (InvalidArgumentException $e) {
            $warnings[] = $e->getMessage();
        } catch (Throwable $e) {
            $warnings[] = '高德补查暂不可用，请核对服务配置或稍后重试。';
        }
    }
    if (!$candidates) {
        $warnings[] = '未找到匹配的网点，请调整关键词或手动填写核实后的资料。';
    } elseif (count($candidates) > 1) {
        $warnings[] = '匹配到多个网点，请核对名称和地址后选择。';
    }
    try {
        $similar = letter_ai_similar_letter($pdo, $candidates, $draft['items']);
        if ($similar) $warnings[] = "未回收信件 {$similar} 与候选网点和戳种相似，请核对是否重复建单。";
    } catch (PDOException $e) {
        $warnings[] = '暂时无法检查相似信件，请手动核对是否重复。';
    }
    return ['candidates'=>array_values($candidates), 'warnings'=>array_values(array_unique($warnings))];
}
