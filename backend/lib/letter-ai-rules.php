<?php
declare(strict_types=1);

// 只识别明确的数量。像“两三张”“一百二”这样的口语约数交给用户核对。
function letter_ai_number(string $word): ?int {
    if (preg_match('/^\d{1,4}$/D',$word)) {
        $number=(int)$word;
        return $number>=1 && $number<=1000 ? $number : null;
    }
    if ($word==='一千') return 1000;
    $digit=['一'=>1,'二'=>2,'两'=>2,'三'=>3,'四'=>4,'五'=>5,'六'=>6,'七'=>7,'八'=>8,'九'=>9];
    if (isset($digit[$word])) return $digit[$word];
    if (!preg_match('/^(?:([一二两三四五六七八九])百)?(?:([一二三四五六七八九]?)十([一二三四五六七八九])?|零([一二三四五六七八九]))?$/uD',$word,$m)) return null;
    $hundreds=$digit[$m[1]??'']??0;
    if (!$hundreds && !empty($m[4])) return null;
    $tens=str_contains($word,'十') ? ($digit[$m[2]]??1) : 0;
    return ($hundreds*100+$tens*10+($digit[$m[3]??'']??$digit[$m[4]??'']??0)) ?: null;
}

function letter_ai_explicit_total(string $text): ?int {
    $text=mb_convert_kana($text,'n','UTF-8');
    $count='([0-9零一二两三四五六七八九十百千]+)\s*(?:张|枚|件|封|份|个)';
    if (preg_match_all('/(?:一共|总共|总计|合计|共计|共|总(?:件?数|量))\s*(?:是|为|改成|改为|要|寄|[:：])?\s*'.$count.'/u',$text,$matches)) {
        return count($matches[1])===1 && !preg_match('/(?:每[人种位]|各|不是|并非|不要)\s*(?:一共|总共|共|合计)/u',$text)
            ? letter_ai_number($matches[1][0]) : null;
    }
    // “帮我寄两张明信片去…，一张…一张…”的开头已经声明了整单数量。
    if (!preg_match('/^(?:请|麻烦|帮我|帮忙|给我|我想|我要|想|能否|可以|这次|\s)*(?:邮寄|寄出|寄|捎|带上)\s*'.$count.'\s*(?:明信片|信封|戳卡|邮票|卡片|邮简)(.*)$/usD',$text,$m)) return null;
    if (preg_match('/(?:还有|另|再|加|外加)\s*(?:外|有|寄|带|加)?\s*[0-9一二两三四五六七八九十百千]|(?:另|再)(?:给|帮)|[0-9一二两三四五六七八九十百千]\s*[张枚件封]\s*(?:明信片|信封|戳卡|邮票|卡片|邮简)/u',$m[2])) return null;
    return letter_ai_number($m[1]);
}

// 只摘录短指令。尤其要把“分别寄回”与“别寄回”区分开。
function letter_ai_negative_clauses(string $message): string {
    $pattern='/(?<![分特个识区类告差级])(?:先|暂时|这次|请|千万|暂|还|暂且|就)?'
        .'(?:别|不要|不必|不用|不许|不想|不宜|不准|不需要|不)(?:再|急着|着急|急|直接|马上|先|现在|给我)*'
        .'(?:(?:跟|和|同|把|将|与|连同)[\p{Han} ]{1,24}?)?'
        .'(?:合并|合寄|一起|拼寄|单独|分开|寄回来?|寄来|寄出|寄走|退回|回寄|回邮)'
        .'(?:在一起|一起|给我|再|合并|单独|分开|寄回来?|寄出|寄走|寄来|回寄|回邮|退回|寄|发|了)*'
        .'(?:[，, ]*(?:等我通知|等我确认|等通知|分别寄回|分开寄回|单独寄回))?/u';
    preg_match_all($pattern,$message,$matches);
    return implode('，',array_unique($matches[0]));
}

function letter_ai_reconcile(array $draft, string $text, ?array $previous): array {
    // 道路不能用作行政区过滤条件，例如“南昌上海路”与“上海路邮政支局”。
    $street=preg_replace('/(?:邮政支局|邮政所|邮政局|邮局|支局|邮所)$/u','',$draft['keyword']);
    if (preg_match('/^.{1,}(?:街|路|巷|弄|大道|胡同)$/uD',$street) && str_ends_with($draft['region'],$street)) {
        $city=trim(mb_substr($draft['region'],0,-mb_strlen($street)));
        if (mb_strlen($city)>=2) $draft['region']=$city;
    }
    $explicit=letter_ai_explicit_total($text);
    $warnings=[];
    if ($explicit!==null) {
        if ($draft['total_quantity']!==null && $draft['total_quantity']!==$explicit) $warnings[]='模型总数与原文不同，已保留原文总数，请核对明细。';
        $draft['total_quantity']=$explicit;
    } elseif ($previous!==null) {
        $prior=$previous['total_quantity'];
        // 只按可核实的明细变化调整总数，不用明细合计抹去原有冲突。
        $old=array_column($previous['items'],'quantity');
        $new=array_column($draft['items'],'quantity');
        if ($old===$new && !preg_match('/总数|总量|一共|合计|总共/u',$text)) {
            $draft['total_quantity']=$prior;
        } elseif (!in_array(null,$old,true) && !in_array(null,$new,true)) {
            $delta=array_sum($new)-array_sum($old);
            if ($prior!==null && $prior+$delta>0 && $prior+$delta<=1000
                && (!$delta || preg_match('/加|增|添|补|再来|多要|少要|减|少寄|去掉|删|取消|改成|改为/u',$text))) {
                $draft['total_quantity']=$prior+$delta;
            } elseif ($prior===null && preg_match('/再加|追加|增加|再来|减掉|减少/u',$text)) {
                $draft['total_quantity']=null;
            }
        }
    }
    $negative=letter_ai_negative_clauses($text);
    if ($negative!=='') {
        if (!str_contains($draft['return_request'],$negative)) {
            if (mb_strlen($negative)>1000) throw new InvalidArgumentException('寄回要求超过 1000 字，请拆分留言。');
            $draft['return_request']=$negative;
            $warnings[]='已按原文保留否定寄回要求，请核对后再建单。';
        }
    } elseif ($previous!==null && !preg_match('/寄回|回寄|回邮|退回|一起|合并|合寄|单独|分开|暂存|先留|寄出|寄走|收件|寄来|退寄/u',$text)) {
        $draft['return_request']=$previous['return_request'];
    }
    // 能精确核对时，以程序计算结果为准，避免模型把 3+1=4 也提示成冲突。
    $quantities=array_column($draft['items'],'quantity');
    $balanced=$quantities && !in_array(null,$quantities,true) && array_sum($quantities)===$draft['total_quantity'];
    foreach ($draft['warnings'] as $warning) {
        if ($balanced && preg_match('/(?:总数|总量|总件数|明细|合计|数量).{0,24}(?:不一致|不符|冲突|矛盾|不匹配|不相等|未更新|有误)/u',$warning)
            && !preg_match('/重复|分配|缺少|同名/u',$warning)) {
            foreach (preg_split('/[，,。；;]+/u',$warning) as $part) {
                if (preg_match('/寄回|回寄|合并|是否合寄|参与人|邮局|地址/u',$part)) $warnings[]=$part;
            }
        } else $warnings[]=$warning;
    }
    $draft['warnings']=array_slice(array_unique($warnings),0,20);
    return $draft;
}
