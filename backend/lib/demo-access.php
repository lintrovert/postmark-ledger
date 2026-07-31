<?php
declare(strict_types=1);

const POSTMARK_DEMO_DIRECTORY = __DIR__.'/../data/demo-offices-synthetic.sqlite';

function postmark_demo_areas(): array {
    static $areas;
    if ($areas!==null) return $areas;
    $areas=[];
    foreach (['甲','乙','丙','丁'] as $p=>$province) {
        $prefix=(string)(95+$p);
        $cities=[];
        foreach (['一','二','三','四'] as $c=>$city) {
            $cityPrefix=$prefix.sprintf('%02d',$c+1);
            $districts=[];
            foreach (['一','二','三','四'] as $d=>$district) {
                $districts[$cityPrefix.sprintf('%02d',$d+1)]='模拟第'.$district.'区';
            }
            $cities[$cityPrefix.'00']=['name'=>'演示第'.$city.'市','districts'=>$districts];
        }
        $areas[$prefix.'0000']=['name'=>'演示'.$province.'省','cities'=>$cities];
    }
    return $areas;
}

function postmark_demo_user(?array $user): bool {
    return strcasecmp((string)($user['username'] ?? ''), 'demo') === 0;
}

// Resolve this policy from the authenticated tenant on every request. New APIs
// stay closed until their data source and side effects have been reviewed.
function postmark_demo_allows(string $endpoint, string $method): bool {
    $tenant=$GLOBALS['platform_tenant']['id'];
    foreach (['owner','tenant'] as $selector) {
        if (isset($_GET[$selector]) && $_GET[$selector]!==$tenant) return false;
    }
    if ($endpoint === 'auth.php' && $method === 'POST') {
        return in_array($_GET['action'] ?? '', ['', 'session', 'activity', 'logout'], true);
    }
    if ($endpoint === 'post-offices.php' && $method === 'POST') {
        return in_array(read_json()['action'] ?? '', ['spb-search', 'address-book'], true);
    }
    if ($method !== 'GET') return false;
    if ($endpoint==='workdesk.php') return in_array($_GET['view']??'tasks',['tasks','history','presets','preset','replacements'],true);
    return in_array($endpoint, ['site.php', 'letters.php', 'letter-pool.php', 'letter-images.php',
        'dispatch.php', 'unit-events.php', 'letter-units-print.php', 'return-print.php',
        'settings.php', 'office-directory.php'], true);
}
