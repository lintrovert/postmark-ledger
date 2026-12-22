<?php
declare(strict_types=1);

require_once __DIR__.'/../backend/lib/letter-ai-candidates.php';
require_once __DIR__.'/../backend/lib/postmark-spb.php';

$file = tempnam(sys_get_temp_dir(), 'letter-ai-');
if (!$file) throw new RuntimeException('测试临时名录不可用。');
$checks = 0;
$check = static function(bool $ok, string $label) use (&$checks): void {
    if (!$ok) throw new RuntimeException($label);
    $checks++;
};
$warnings = static fn(array $result): string => implode("\n", $result['warnings']);
$tenant = static function(): PDO {
    $db = new PDO('sqlite::memory:');
    $db->sqliteCreateFunction('SHA2', static fn($s, $n) => hash('sha256', $s), 2);
    $db->exec("CREATE TABLE postmark_letters (
        id INTEGER PRIMARY KEY,record_kind TEXT DEFAULT 'postmark',letter_no TEXT,
        institution_name TEXT,address TEXT,postal_code TEXT,requested_postmark TEXT NOT NULL DEFAULT '',returned_date TEXT,
        return_address TEXT DEFAULT '私有地址',notes TEXT DEFAULT '私有备注'
    );
    CREATE TABLE postmark_pool_items(letter_id INTEGER,name TEXT,stamp_name TEXT)");
    return $db;
};

try {
    $db = new PDO('sqlite:'.$file);
    spb_schema($db);
    $db->exec("INSERT INTO offices VALUES
        ('a','示例阁邮政支局','江西省南昌市东湖区','江西省南昌市东湖区模拟街1号','010100'),
        ('b','示例阁邮政支局','江西省南昌市西湖区','江西省南昌市西湖区模拟街2号','010200'),
        ('c','示例阁邮政支局','测试省演示市','测试省演示市南昌路3号','010300'),
        ('d','旧称邮局','江西省南昌市','江西省南昌市样本街4号','010400');
        INSERT INTO edits VALUES('d','新称邮局',NULL,NULL)");
    $check((int)$db->query('SELECT COUNT(*) FROM office_fts')->fetchColumn() === 4, '隔离名录触发 FTS5 索引');
    $db = null;
    $a = $tenant();
    $b = $tenant();
    $a->exec("INSERT INTO postmark_letters(id,letter_no,institution_name,address,postal_code) VALUES
        (1,'PM-EXAMPLE-1','示例阁邮政支局','江西省南昌市东湖区模拟街1号','010100'),
        (2,'PM-EXAMPLE-2','示例阁旧址邮局','江西省南昌市旧址街5号','010500');
        INSERT INTO postmark_pool_items VALUES(1,'明信片','风景戳')");
    $b->exec("INSERT INTO postmark_letters(id,letter_no,institution_name,address,postal_code,record_kind,requested_postmark,returned_date) VALUES
        (3,'PM-EXAMPLE-3','示例阁邮政支局','江西省南昌市东湖区模拟街1号','010101','postmark','风景戳','2025-01-20'),
        (4,'PC-EXAMPLE-4','示例阁其他收件人','江西省南昌市示例巷','010102','postcard','',NULL)");
    $a->exec('PRAGMA query_only=ON');
    $b->exec('PRAGMA query_only=ON');
    $draft = [
        'region'=>'南昌', 'keyword'=>'示例阁邮局', 'nearby'=>true, 'return_request'=>'和之前的东西一起寄回',
        'items'=>[['name'=>'明信片', 'stamp_name'=>'风景戳', 'quantity'=>2, 'participant'=>'合成昵称']],
    ];
    $calls = [];
    $map = static function(...$args) use (&$calls): array {
        $calls[] = $args;
        return postmark_amap_results(['status'=>'1','pois'=>[
            ['name'=>'示例阁邮局','pname'=>'江西省','cityname'=>'南昌市','adname'=>'东湖区','address'=>'地图示例街6号'],
            ['name'=>'示例阁邮政储蓄银行','cityname'=>'南昌市','address'=>'模拟街7号'],
            ['name'=>'示例阁景点','cityname'=>'南昌市','address'=>'模拟街8号'],
            ['name'=>'示例阁邮政所','cityname'=>'南昌市','address'=>'模拟街9号','postcode'=>'010900'],
        ]]);
    };
    $result = letter_ai_candidates($a, $draft, false, $file, $map);
    $check(!$calls, '默认无外查');
    $rows = $result['candidates'];
    $check(count($rows) === 3 && !str_contains(json_encode($rows, JSON_UNESCAPED_UNICODE), '南昌路'), '按地区筛选并合并相同网点');
    $check($rows[0]['postal_code'] === '010100' && $rows[2]['source'] === '用过的邮局', '名录优先，保留邮编前导零与账号历史来源');
    $check(str_contains($warnings($result), '重名') && str_contains($warnings($result), '距离'), '重名与距离提示');
    $check(str_contains($warnings($result), 'PM-EXAMPLE-1') && str_contains($warnings($result), '一起寄回'), '未回收相似单和合并寄回提示');
    $check(!str_contains(json_encode($result, JSON_UNESCAPED_UNICODE), '私有'), '历史备注及回邮地址未暴露');
    $other = letter_ai_candidates($b, $draft, false, $file, $map);
    $check(count($other['candidates']) === 2 && !str_contains($warnings($other), 'PM-EXAMPLE'), '账号间无历史串读');
    $check(str_contains($warnings($other), '邮编不一致') && !str_contains($warnings($other), '重复建单'), '已回收和普通明信片不算重复，旧址邮编冲突给出提示');
    $joined = letter_ai_candidates($a, ['keyword'=>'南昌示例阁'] + $draft, false, $file, $map);
    $check($joined['candidates'] === $rows, '兼容地名和网点连写');
    $refined = letter_ai_candidates($a, ['region'=>'江西南昌西湖区'] + $draft, false, $file, $map);
    $check(count($refined['candidates']) === 1 && !str_contains($warnings($refined), 'PM-EXAMPLE'), '多级地域匹配且同名异址不算重复');
    $edited = letter_ai_candidates($a, ['keyword'=>'新称'] + $draft, false, $file, $map);
    $check($edited['candidates'][0]['detail'] === '本站修订', '采用名录本地修订');
    $none = letter_ai_candidates($a, ['keyword'=>'不存在的地标'] + $draft, false, $file, $map);
    $check(!$none['candidates'] && str_contains($warnings($none), '未找到'), '无命中不编造网点');
    $empty = letter_ai_candidates($a, ['keyword'=>'附近的邮局'] + $draft, true, $file, $map);
    $check(!$empty['candidates'] && !$calls, '通用词不触发外查或漫查');
    $missing = letter_ai_candidates($a, $draft, false, $file.'.missing', $map);
    $check(count($missing['candidates']) === 2 && str_contains($warnings($missing), '暂无数据'), '名录缺失仍可查历史');
    $mapResult = letter_ai_candidates($a, ['keyword'=>'示例阁','nearby'=>false] + $draft, true, $file, $map);
    $check($calls === [['示例阁 邮局','南昌']], '确认后仅向地图传网点关键词和地区');
    $mapRows = array_values(array_filter($mapResult['candidates'], static fn($r) => $r['source'] === '高德地图'));
    $check(array_column($mapRows,'postal_code') === ['', '010900'], '过滤非邮局地点及推断的行政区通用邮编');
    $blocked = letter_ai_candidates($a, ['keyword'=>'示例阁 电话12345678900'] + $draft, true, $file, $map);
    $check(count($calls) === 1 && str_contains($warnings($blocked), '高德补查'), '疑似联系方式不外发');
    $offline = letter_ai_candidates($b, $draft, true, $file, static function() { throw new RuntimeException('不应泄漏的内容'); });
    $check(count($offline['candidates']) === 2 && str_contains($warnings($offline), '暂不可用') && !str_contains($warnings($offline), '泄漏'), '地图失败保留名录且隐藏异常细节');
    $noMap = letter_ai_candidates($b, ['nearby'=>false]+$draft, true, $file, static fn() => []);
    $check(str_contains($warnings($noMap), '未查到额外'), '补查无新增明确提示');
    $q=['keyword'=>'测试阁','return_request'=>'先别合并寄回']+$draft;
    $searches=$aroundCalls=[];
    $find=static function(...$args) use (&$searches): array {
        $searches[]=$args;
        return postmark_amap_results(['status'=>'1','pois'=>[
            ['id'=>'a','name'=>'测试阁(地铁站)','cityname'=>'南昌市','location'=>'115.8001,28.6601'],
            ['id'=>'b','name'=>'测试阁','cityname'=>'南昌市','location'=>'115.8002,28.6602'],
            ['id'=>'c','name'=>'测试阁','cityname'=>'另一个市','location'=>'111.1111,33.3333'],
        ]]);
    };
    $around=static function(...$args) use (&$aroundCalls): array {
        $aroundCalls[]=$args;
        $base=['pname'=>'江西省','cityname'=>'南昌市','adname'=>'东湖区','address'=>'模拟街1号','typecode'=>'070400'];
        $places=[
            ['name'=>'另一邮政所','distance'=>'1450','address'=>'模拟街9号'],
            ['name'=>'中国邮政(示例阁邮政支局)','distance'=>'390'],
            ['name'=>'中国邮政(示例阁邮政支局)','distance'=>'391'],
            ['name'=>'邮政客服中心','distance'=>'35'],
            ['name'=>'邮政报刊亭','distance'=>'30'],
            ['name'=>'某邮政局(投递部)','distance'=>'215'],
            ['name'=>'中国邮政储蓄银行(某邮政所)','distance'=>'230'],
            ['name'=>'邮政所宿舍','distance'=>'125'],
            ['name'=>'中国邮政(模拟主题邮局)(暂停营业)','distance'=>'105'],
            ['name'=>'临时邮政所（已关闭）','distance'=>'38'],
            ['name'=>'邮政支局','distance'=>'351','typecode'=>'200100'],
            ['name'=>'异地邮政所','distance'=>'310','cityname'=>'另一个市'],
            ['name'=>'过远邮政所','distance'=>'3001'],
            ['name'=>'不明邮政所','distance'=>[]],
        ];
        return postmark_amap_results(['status'=>'1','pois'=>array_map(fn($row)=>$row+$base,$places)],true);
    };
    $near=letter_ai_candidates($a,$q,true,$file,$find,$around);
    $check($searches===[['测试阁','南昌']] && $aroundCalls===[['115.8002,28.6602']], '先用城市和地标定位，再只传确切地标坐标');
    $check($near['center']==='测试阁' && array_column($near['candidates'],'distance_m')===[390,1450], '近到远排序、按区域及业务过滤并去重');
    $check($near['candidates'][0]['postal_code']==='010100' && $near['candidates'][0]['institution_name']==='示例阁邮政支局'
        && str_contains($near['candidates'][0]['detail'],'390 米'),'同区唯一同名网点使用名录地址与邮编，显示高德距离');
    $check(str_contains($warnings($near),'特别限制') && !str_contains($warnings($near),'需要一起寄回') && !str_contains($warnings($near),'未找到匹配'), '否定寄回不提示合并');
    $choices=static fn()=>[
        ['id'=>'L1','name'=>'测试阁','location'=>'116,28','region'=>'南昌市','address'=>'模拟甲路'],
        ['id'=>'L2','name'=>'测试阁','location'=>'116,29','region'=>'南昌市','address'=>'模拟乙路']
    ];
    $pick=letter_ai_candidates($a,$q,true,$file,$choices,$around);
    $check(count($pick['landmarks'])===2 && !$pick['candidates'] && count($aroundCalls)===1,'重名地标先选择，不擅自查询');
    $wrong=letter_ai_candidates($a,$q,true,$file,$choices,$around,'X');
    $check(count($wrong['landmarks'])===2 && count($aroundCalls)===1,'未知 ID 不能指定中心');
    letter_ai_candidates($a,$q,true,$file,$choices,$around,'L2');
    $check($aroundCalls[1]===['116,29'],'重查验证 ID 后使用选定地标');
    $unresolved=letter_ai_candidates($b,$q,true,$file,static fn()=>[],$around);
    $check(str_contains($warnings($unresolved),'未能定位') && count($aroundCalls)===2,'无地标不编造中心');
    $unlocated=letter_ai_candidates($b,['region'=>'']+$q,true,$file,$find,$around);
    $check(count($searches)===1 && str_contains($warnings($unlocated),'城市'),'城市为空不调用高德');
    $failed=letter_ai_candidates($b,$draft,true,$file,static fn()=>[
        ['name'=>'示例阁邮局','region'=>'南昌市','id'=>'z','location'=>'115,28']
    ],static fn()=>throw new RuntimeException('hidden'));
    $check(count($failed['candidates'])===2 && str_contains($warnings($failed),'暂不可用') && !str_contains($warnings($failed),'hidden'),'周边接口失败保留本地候选');
    echo "网点候选检查通过，共 {$checks} 项。\n";
} finally {
    $db = null;
    unlink($file);
}
