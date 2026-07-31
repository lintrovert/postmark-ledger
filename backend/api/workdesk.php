<?php
declare(strict_types=1);
require __DIR__.'/../lib/bootstrap.php';
require_once __DIR__.'/../lib/dispatch.php';
handle_cors();header('Cache-Control: no-store');require_admin();
$permissions=postmark_permissions();
if (!$permissions['cards']) json_response(['error'=>'没有寄送资料权限。'],403);
try {
    $db=db();
    if ($_SERVER['REQUEST_METHOD']==='GET') {
        $view=$_GET['view']??'tasks';
        $page=filter_var($_GET['page']??1,FILTER_VALIDATE_INT,['options'=>['min_range'=>1,'max_range'=>1000000]]);
        if (!$page) throw new InvalidArgumentException('页码无效');
        $offset=($page-1)*25;
        $args=[];
        if ($view==='tasks') {
            $days=filter_var($_GET['days']??30,FILTER_VALIDATE_INT,['options'=>['min_range'=>1,'max_range'=>3650]]);
            if (!$days) throw new InvalidArgumentException('天数须为 1–3650');
            $sql=match($_GET['kind']??'late'){
                'late'=>"SELECT id AS letter_id,letter_no AS label,institution_name AS detail,DATEDIFF(CURRENT_DATE,sent_date) AS days FROM postmark_letters WHERE record_kind='postmark' AND returned_date IS NULL AND sent_date<=DATE_SUB(CURRENT_DATE,INTERVAL $days DAY) ORDER BY sent_date,id",
                'missing'=>"SELECT u.letter_id,u.code AS label,CONCAT(l.letter_no,' · ',COALESCE(m.display_name,'自留')) AS detail FROM postmark_units u JOIN postmark_pool_items i ON i.id=u.item_id JOIN postmark_letters l ON l.id=u.letter_id LEFT JOIN postmark_pool_members m ON m.id=u.member_id LEFT JOIN postmark_replacements r ON r.original_id=u.id LEFT JOIN postmark_pool_plans p ON p.letter_id=u.letter_id WHERE r.original_id IS NULL AND i.mailing_mode<>'direct' AND (u.origin_status IN ('lost','damaged') OR (u.origin_status='pending' AND p.inventory_closed=1)) ORDER BY u.letter_id,u.id",
                'pack'=>"SELECT u.letter_id,u.code AS label,m.display_name AS detail".dispatch_from_sql()." WHERE ".dispatch_state_sql()."='ready' ORDER BY m.display_name,u.id",
                'ship'=>"SELECT id AS batch_id,batch_no AS label,display_name AS detail,public_token AS batch_token FROM postmark_dispatch_batches WHERE status='draft' ORDER BY id",
                default=>throw new InvalidArgumentException('待办类型无效')
            };
        } elseif ($view==='history') {
            $sql="SELECT id AS letter_id,letter_no AS label,requested_postmark AS detail,sent_date,returned_date,DATEDIFF(returned_date,sent_date) AS days,(SELECT COUNT(*) FROM postmark_images WHERE letter_id=l.id) AS images FROM postmark_letters l WHERE record_kind='postmark' AND institution_name=? AND address=? ORDER BY sent_date DESC,id DESC";
            $args=[$_GET['name']??'',$_GET['address']??''];
            foreach ($args as $v) if (!is_string($v)||mb_strlen($v)>2000) throw new InvalidArgumentException('网点资料无效');
        } elseif ($view==='presets') {
            $sql='SELECT * FROM postmark_office_presets ORDER BY name,id';
        } elseif ($view==='office') {
            require_once __DIR__.'/../lib/postmark-spb.php';
            $directory=new PDO('sqlite:'.SPB_DATABASE,null,null,[PDO::SQLITE_ATTR_OPEN_FLAGS=>PDO::SQLITE_OPEN_READONLY]);
            $q=$directory->prepare('SELECT name,address,postal_code FROM catalog WHERE id=?');$q->execute([$_GET['id']??'']);json_response(['data'=>$q->fetch(PDO::FETCH_ASSOC)?:null]);
        } elseif ($view==='preset') {
            $q=$db->prepare('SELECT * FROM postmark_office_presets WHERE id=?');$q->execute([(int)($_GET['id']??0)]);
            json_response(['data'=>$q->fetch()?:null]);
        } elseif ($view==='replacements') {
            $sql="SELECT a.code AS original,b.code AS replacement,b.letter_id,b.recipient_status,b.delivered_date,m.display_name,d.batch_no,d.sent_date FROM postmark_replacements r JOIN postmark_units a ON a.id=r.original_id JOIN postmark_units b ON b.id=r.replacement_id LEFT JOIN postmark_pool_members m ON m.id=b.member_id LEFT JOIN postmark_dispatch_entries e ON e.unit_id=b.id LEFT JOIN postmark_dispatch_batches d ON d.id=e.batch_id ORDER BY r.original_id DESC";
        } else throw new InvalidArgumentException('查询类型无效');
        $q=$db->prepare($sql." LIMIT 26 OFFSET $offset");$q->execute($args);$rows=$q->fetchAll();
        json_response(['data'=>['rows'=>array_slice($rows,0,25),'more'=>count($rows)>25]]);
    }
    if ($_SERVER['REQUEST_METHOD']!=='POST') json_response(['error'=>'请求方式无效'],405);
    if (!$permissions['manage_records']) json_response(['error'=>'没有编辑权限。'],403);
    $in=read_json();$action=$in['action']??'';
    if ($action==='link') {
        $db->beginTransaction();
        $codes=[$in['original']??'',$in['replacement']??''];
        foreach ($codes as $code) if(!is_string($code)||$code===''||mb_strlen($code)>200)throw new InvalidArgumentException('请输入两个实物编码');
        $q=$db->prepare('SELECT u.*,m.participant_id,p.inventory_closed,i.mailing_mode FROM postmark_units u LEFT JOIN postmark_pool_members m ON m.id=u.member_id LEFT JOIN postmark_pool_plans p ON p.letter_id=u.letter_id JOIN postmark_pool_items i ON i.id=u.item_id WHERE u.code IN (?,?) ORDER BY u.id FOR UPDATE');
        $q->execute($codes);$rows=$q->fetchAll();
        if (count($rows)!==2 || $rows[0]['code']!==$codes[0] || $rows[0]['participant_id']!==$rows[1]['participant_id']) throw new InvalidArgumentException('请选同一归属的原件与其后新建的补件');
        $a=$rows[0];if (!in_array($a['origin_status'],['lost','damaged','resend'],true) && !in_array($a['recipient_status'],['lost','damaged','resend'],true) && !($a['origin_status']==='pending' && $a['inventory_closed'] && $a['mailing_mode']!=='direct'))throw new InvalidArgumentException('原件尚未标记缺失、损坏或补寄');
        $db->prepare('INSERT INTO postmark_replacements VALUES(?,?)')->execute([$a['id'],$rows[1]['id']]);$db->commit();
    } elseif ($action==='favorite') {
        foreach (['name'=>160,'address'=>2000,'postal_code'=>20,'notes'=>1000,'recipient'=>128] as $field=>$max) {
            $v=$in[$field]??'';if(!is_string($v)||mb_strlen($v)>$max)throw new InvalidArgumentException('收藏资料格式无效');$in[$field]=trim($v);
        }
        if (!$in['name']||!$in['address'])throw new InvalidArgumentException('请填写网点名称和地址');
        $coords=[];
        foreach (['longitude'=>180,'latitude'=>90] as $field=>$max) {
            $v=$in[$field]??'';if($v!=='' && (!is_numeric($v)||abs((float)$v)>$max))throw new InvalidArgumentException('坐标无效');$coords[]=$v===''?null:(float)$v;
        }
        if (($coords[0]===null)!==($coords[1]===null))throw new InvalidArgumentException('请同时填写经纬度');
        $values=[$in['name'],$in['address'],$in['postal_code'],$in['recipient'],$in['notes'],...$coords];
        $key=hash('sha256',$in['name']."\0".$in['address']);
        if (isset($in['id'])) {
            $q=$db->prepare('UPDATE postmark_office_presets SET office_key=?,name=?,address=?,postal_code=?,recipient=?,notes=?,longitude=?,latitude=?,revision=revision+1 WHERE id=? AND revision=?');$q->execute([$key,...$values,$in['id'],$in['revision']??0]);if(!$q->rowCount())throw new DomainException('收藏已变更，请刷新');
        } else $db->prepare('INSERT INTO postmark_office_presets(office_key,name,address,postal_code,recipient,notes,longitude,latitude) VALUES(?,?,?,?,?,?,?,?)')->execute([$key,...$values]);
    } elseif ($action==='unfavorite') {
        $q=$db->prepare('DELETE FROM postmark_office_presets WHERE id=? AND revision=?');$q->execute([$in['id']??0,$in['revision']??0]);if(!$q->rowCount())throw new DomainException('收藏已变更，请刷新');
    } else throw new InvalidArgumentException('操作无效');
    json_response(['data'=>['ok'=>true]]);
} catch(Throwable $e) {
    if(isset($db)&&$db->inTransaction())$db->rollBack();
    if($e instanceof InvalidArgumentException)json_response(['error'=>$e->getMessage()],422);
    if($e instanceof DomainException||($e instanceof PDOException && $e->getCode()==='23000'))json_response(['error'=>'记录已关联、已收藏或发生变更，请刷新核对。'],409);
    json_response(['error'=>'寄送工作台暂时不可用。'],503);
}

