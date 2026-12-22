<?php
declare(strict_types=1);

require_once __DIR__.'/postmark-spb.php';
require_once __DIR__.'/postmark-office-book.php';
require_once __DIR__.'/letter-ai-map.php';
require_once __DIR__.'/letter-ai-rules.php';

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

function letter_ai_candidates(PDO $pdo, array $draft, bool $useMap, ?string $directory=null, ?callable $mapSearch=null,
                              ?callable $around=null, string $landmarkId=''): array {
    $warnings = $candidates = $names = $landmarks = [];
    $center='';
    $region = trim($draft['region']);
    $keyword = trim($draft['keyword']);
    if (letter_ai_negative_clauses($draft['return_request'])!=='') {
        $warnings[] = '寄回有特别限制，请按原文核对是否暂缓或分开寄回。';
    } elseif (preg_match('/之前|以前|上次|一起|合并|合寄|攒/u', $draft['return_request'])) {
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
    $add = static function(array $row, string $source, string $detail='', ?int $distance=null) use (&$candidates, &$names, &$warnings, $places) {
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
            if ($distance!==null && !isset($candidates[$id]['distance_m'])) {
                $candidates[$id]['distance_m']=$distance;
                $candidates[$id]['detail']=$detail;
            }
            return;
        }
        if (isset($names[$name])) $warnings[] = '存在重名网点，请根据详细地址区分。';
        if ($address === '') $warnings[] = '有候选网点缺少街道地址，请补充核实。';
        $names[$name] = true;
        $candidates[$id] = ['institution_name'=>$name,'address'=>$address,'postal_code'=>$postal,
            'source'=>$source,'detail'=>$detail];
        if ($distance!==null) $candidates[$id]['distance_m']=$distance;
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
            $place=$draft['nearby'] ? preg_replace('/(?:附近|周围|周边|旁边)(?:的)?(?:邮局|邮政支局|邮政所)?$/u','',$keyword) : $keyword;
            $lookup=letter_ai_map_lookup($place,$region,$draft['nearby'],$landmarkId,$mapSearch,$around);
            $landmarks=$lookup['landmarks'];
            $center=$lookup['center'];
            foreach ($lookup['rows'] as $row) {
                if (($row['postal_source'] ?? '') !== 'office') $row['postal_code'] = '';
                if ($center==='') {
                    $add($row,'高德地图','地图地点，请核实是否办理邮政业务');
                    continue;
                }
                $branch=letter_ai_match_branch($row,$directory);
                $detail='距'.$center.'直线约 '.$row['distance_m'].' 米';
                if ($branch && $branch['address']!==$row['address']) {
                    $detail.=' · 名录地址与地图不同，请核对。地图地址为'.($row['address']?:'未提供');
                }
                $add($branch??$row,$branch?'高德地图 · 名录同名网点':'高德地图',$detail,$row['distance_m']);
            }
            if ($landmarks) $warnings[]='请先选择要查询的地标。';
            elseif ($center!=='') {
                uasort($candidates,static fn($a,$b)=>($a['distance_m']??PHP_INT_MAX)<=>($b['distance_m']??PHP_INT_MAX));
                $warnings[]=array_column($candidates,'distance_m')?'直线距离仅供参考，请核实网点营业情况及可盖戳种。':'高德未找到该地标 3 公里内符合条件的邮局，请换个地标或手动核对。';
            } elseif ($before === count($candidates)) $warnings[] = '高德未查到额外的匹配网点。';
        } catch (InvalidArgumentException $e) {
            $warnings[] = $e->getMessage();
        } catch (Throwable $e) {
            $warnings[] = '高德补查暂不可用，请核对服务配置或稍后重试。';
        }
    }
    if ($draft['nearby'] && !$useMap) $warnings[]='按名称检索无法确认距离，可用高德查询地标周边 3 公里内的邮局。';
    if (!$candidates && !$landmarks && $center==='') {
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
    return ['candidates'=>array_values($candidates), 'warnings'=>array_values(array_unique($warnings)),
        'landmarks'=>$landmarks,'center'=>$center];
}
