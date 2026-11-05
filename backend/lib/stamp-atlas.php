<?php
declare(strict_types=1);
require_once __DIR__.'/spb-areas.php';

function atlas_text(array $input,string $key,int $limit): string {
    $value=$input[$key]??'';
    if (!is_string($value)||str_contains($value,"\0")||mb_strlen($value)>$limit) throw new InvalidArgumentException('字段内容无效或过长：'.$key);
    return trim($value);
}
function atlas_place(array $input): array {
    $p=atlas_text($input,'province',6);$c=atlas_text($input,'city',6);$d=atlas_text($input,'district',6);
    $areas=spb_areas();
    if (($p!==''&&!isset($areas[$p]))||($c!==''&&!isset($areas[$p]['cities'][$c]))||($d!==''&&!isset($areas[$p]['cities'][$c]['districts'][$d]))) throw new InvalidArgumentException('省市区县不匹配。');
    return ['province'=>$p,'city'=>$c,'district'=>$d];
}
function atlas_category(string $value): string {
    return match($value) {
        '景戳','风景戳','风景日戳（景戳）'=>'风景日戳',
        '日戳'=>'普通日戳',
        default=>$value
    };
}
function atlas_devices(string $value): string {
    $tags=preg_split('~[、,，/]+~u',$value,-1,PREG_SPLIT_NO_EMPTY);
    $tags=array_map(static fn($tag)=>trim($tag)==='回魔'?'回墨':trim($tag),$tags);
    return implode('、',array_unique(array_filter($tags,'strlen')));
}
function atlas_data(array $input): array {
    $data=[];
    foreach (['scope'=>16,'country'=>100,'office_kind'=>60,'office_name'=>160,'address'=>500,'postal_code'=>20,'stamp_name'=>160,'stamp_no'=>60,'stamp_kind'=>60,'device'=>60,'upper_ring'=>180,'lower_ring'=>180] as $key=>$limit) $data[$key]=atlas_text($input,$key,$limit);
    if ($data['stamp_name']===''||!in_array($data['scope'],['domestic','international'],true))throw new InvalidArgumentException('请填写戳名，并选择所在范围。');
    $data['office_kind']=match($data['office_kind']){'支局'=>'邮政支局','所'=>'邮政所',default=>$data['office_kind']};
    $data['stamp_kind']=atlas_category($data['stamp_kind']);
    $data['device']=atlas_devices($data['device']);
    $domestic=$data['scope']==='domestic';
    if($domestic)$data['country']='中国大陆';
    $data+=atlas_place($domestic?$input:[]);
    foreach (['longitude'=>180,'latitude'=>90] as $key=>$limit) {
        $v=$domestic?($input[$key]??''):'';
        if ($v!==''&&$v!==null&&(!is_numeric($v)||abs((float)$v)>$limit))throw new InvalidArgumentException('地图坐标无效。');
        $data[$key]=$v===''||$v===null?null:(float)$v;
    }
    if (($data['longitude']===null)!==($data['latitude']===null))throw new InvalidArgumentException('请同时填写经纬度。');
    return $data;
}
function atlas_shared_table(): string {
    return member_qualified_table($GLOBALS['platform_root_config']['db']['database'],'postmark_atlas_shared');
}
// Fixed codes keep feedback useful without copying hidden submission text back to its owner.
const ATLAS_REVIEW_REASONS=['imprint','inscription','office','classification','duplicate','other'];
function atlas_review_table(string $name): string {
    return member_qualified_table($GLOBALS['platform_root_config']['db']['database'],$name);
}
// Older submissions have no directory ID. Include the address to distinguish
// branches with the same name, and coordinates when no street was supplied.
function atlas_office_key_sql(): string {
    return "SHA2(JSON_ARRAY(a.scope,LOWER(TRIM(a.country)),a.province,a.city,a.district,
        LOWER(TRIM(a.office_name)),LOWER(TRIM(a.address)),
        CASE WHEN TRIM(a.address)='' THEN a.longitude END,
        CASE WHEN TRIM(a.address)='' THEN a.latitude END,
        CASE WHEN TRIM(a.address)='' AND TRIM(a.office_name)='' AND a.longitude IS NULL THEN a.id END),256)";
}
function atlas_reader(PDO $db,array $in,string $owner,bool $admin): array {
    $view=$in['view']??'shared';$table=atlas_shared_table();
    $overview=isset($in['offices']);$office=isset($in['office']);
    $officeRead=$overview||$office;
    if($officeRead && (isset($in['image'])||isset($in['id'])||isset($in['map'])||($overview && $office)))throw new InvalidArgumentException('查询参数无效。');
    if($officeRead && $view==='mine'){
        $from=$table.' a';$where="a.owner_id=? AND a.visibility='approved'";$params=[$owner];$state='a.visibility';
    }elseif($view==='mine'){
        // Mask before applying search, filters, image lookup or pagination. A pending
        // submission can reveal only its ID, revision, timestamp and review state.
        $fields=['scope','country','province','city','district','office_kind','office_name','address','postal_code','stamp_name','stamp_no','stamp_kind','device','upper_ring','lower_ring','longitude','latitude'];
        if(isset($in['image']))$fields[]=($in['image']==='thumb'?'thumbnail':'photo');
        $masked=array_map(static fn($k)=>"CASE WHEN p.visibility='approved' THEN o.$k END AS $k",$fields);
        $from="(SELECT o.id,o.revision,o.updated_at,COALESCE(p.visibility,'pending') AS visibility,
             CASE WHEN p.visibility='approved' AND o.thumbnail IS NOT NULL THEN 1 ELSE 0 END AS has_photo,".implode(',',$masked).
             " FROM postmark_atlas o LEFT JOIN $table p ON p.id=o.id WHERE o.owner_id=?) a";
        $where=isset($in['id'])?"a.visibility='approved'":'1=1';$params=[$owner];$state='a.visibility';
    }
    elseif($view==='shared'||($view==='review'&&$admin)){ $from=$table.' a';$where='a.visibility=?';$params=[$view==='review'?'pending':'approved'];$state='a.visibility'; }
    else throw new InvalidArgumentException('无法读取所选图层。');
    if(isset($in['id'])){
        if(!is_string($in['id'])||!preg_match('/^[a-f0-9]{32}$/D',$in['id']))throw new InvalidArgumentException('邮戳编号无效。');
        $where.=' AND a.id=?';$params[]=$in['id'];
    }
    $access=$where;$accessParams=$params;
    $where='1=1';$params=[];
    foreach(atlas_place($in)+['scope'=>atlas_text($in,'scope',16),'office_kind'=>atlas_text($in,'office_kind',60),'stamp_kind'=>atlas_text($in,'stamp_kind',60),'device'=>atlas_text($in,'device',60),'country'=>atlas_text($in,'country',100)] as $k=>$v){
        if($v==='')continue;
        if($k==='office_kind')$v=match($v){'支局'=>'邮政支局','所'=>'邮政所',default=>$v};
        if($k==='device'){
            foreach(explode('、',atlas_devices($v)) as $tag) {
                $where.=" AND FIND_IN_SET(?,REPLACE(a.device,'、',','))>0";$params[]=$tag;
            }
        }else{$where.=" AND a.$k=?";$params[]=$k==='stamp_kind'?atlas_category($v):$v;}
    }
    $word=atlas_text($in,'query',160);
    if($word!==''){$where.=" AND CONCAT_WS(' ',a.stamp_name,a.stamp_no,a.upper_ring,a.lower_ring,a.office_name,a.address,a.country) LIKE ? ESCAPE '!'";$params[]='%'.strtr($word,['!'=>'!!','%'=>'!%','_'=>'!_']).'%';}
    $officeKey=atlas_office_key_sql();
    if($overview){
        // Aggregate the complete permitted collection. Selecting a stamp without
        // coordinates can still locate its office through another visible stamp.
        $q=$db->prepare("SELECT $officeKey AS office_key,
            MIN(a.scope) AS scope,MIN(a.office_name) AS name,MIN(a.address) AS address,MIN(a.country) AS country,
            MIN(a.province) AS province,MIN(a.city) AS city,MIN(a.district) AS district,
            MIN(CASE WHEN a.scope='domestic' AND a.longitude IS NOT NULL AND a.latitude IS NOT NULL THEN CONCAT(a.longitude,',',a.latitude) END) AS position,
            COUNT(*) AS total,SUM(CASE WHEN $where THEN 1 ELSE 0 END) AS matched
            FROM $from WHERE $access GROUP BY office_key HAVING matched>0 ORDER BY name,address,office_key");
        $q->execute(array_merge($params,$accessParams));
        $offices=$q->fetchAll(PDO::FETCH_ASSOC);
        foreach($offices as &$r){$r['total']=(int)$r['total'];$r['matched']=(int)$r['matched'];}unset($r);
        return ['offices'=>$offices,'coordinate_system'=>'GCJ-02'];
    }
    $where="($access) AND ($where)";$params=array_merge($accessParams,$params);
    if($office){
        if(!is_string($in['office'])||!preg_match('/^[a-f0-9]{64}$/D',$in['office']))throw new InvalidArgumentException('网点编号无效。');
        $where.=" AND $officeKey=?";$params[]=$in['office'];
    }
    if(isset($in['image'])){
        if(!isset($in['id']))throw new InvalidArgumentException('请选择邮戳。');
        $column=$in['image']==='thumb'?'thumbnail':'photo';
        if(isset($in['revision'])){
            $rev=filter_var($in['revision'],FILTER_VALIDATE_INT,['options'=>['min_range'=>1]]);
            if(!$rev)throw new InvalidArgumentException('无效的戳图版本。');
            $where.=' AND a.revision=?';$params[]=$rev;
        }
        $q=$db->prepare("SELECT a.$column FROM $from WHERE $where");$q->execute($params);$bytes=$q->fetchColumn();
        if(!$bytes)json_response(['error'=>'没有可查看的戳图。'],404);
        header('Content-Type: image/jpeg');echo $bytes;exit;
    }
    $page=filter_var($in['page']??1,FILTER_VALIDATE_INT,['options'=>['min_range'=>1,'max_range'=>1000000]]);
    if(!$page)throw new InvalidArgumentException('页码无效。');
    $photoFlag=$view==='mine'&&!$officeRead?'a.has_photo':'(a.thumbnail IS NOT NULL)';
    $q=$db->prepare("SELECT a.id,a.revision,$officeKey AS office_key,$state AS visibility,a.scope,a.country,a.province,a.city,a.district,a.office_kind,a.office_name,a.address,a.postal_code,a.stamp_name,a.stamp_no,a.stamp_kind,a.device,a.upper_ring,a.lower_ring,a.longitude,a.latitude,a.updated_at,$photoFlag AS has_photo FROM $from WHERE $where ORDER BY a.updated_at DESC,a.id LIMIT 13 OFFSET ".(($page-1)*12));
    $q->execute($params);$rows=$q->fetchAll(PDO::FETCH_ASSOC);
    $visible=[];
    foreach(array_slice($rows,0,12) as $row){
        if($view==='mine' && $row['visibility']!=='approved'){
            $row=array_intersect_key($row,array_flip(['id','revision','visibility','updated_at']));
            if ($row['visibility']==='rejected') {
                $reasons=atlas_review_table('postmark_atlas_review_notes');
                $reviews=atlas_review_table('postmark_atlas_reviews');
                $reasonQuery??=$db->prepare("SELECT n.reason_code FROM $reviews r LEFT JOIN $reasons n ON n.review_id=r.id
                    WHERE r.stamp_id=? AND r.revision=? AND r.decision IN ('reject','revoke') ORDER BY r.id DESC LIMIT 1");
                $reasonQuery->execute([$row['id'],$row['revision']]);
                $row['reason_code']=$reasonQuery->fetchColumn()?:null;
            }
        }
        $visible[]=$row;
    }
    return ['rows'=>$visible,'more'=>count($rows)>12,'admin'=>$admin,'schema_version'=>1,'coordinate_system'=>'GCJ-02'];
}

function atlas_map(array $rows): never {
    $markers=[];
    foreach($rows as $i=>$r) if(($r['scope']??null)==='domestic'&&$r['longitude']!==null) {
        $markers[]='mid,0x00843D,'.chr(65+$i).':'.$r['longitude'].','.$r['latitude'];
    }
    if(!$markers)throw new InvalidArgumentException('本页没有已定位的大陆网点。');
    atlas_static_image(['size'=>'900*420','markers'=>implode('|',$markers)]);
}

function atlas_basemap(array $in): never {
    $coords=[];
    foreach(['lng'=>180,'lat'=>85.051129] as $key=>$limit){
        $n=filter_var($in[$key]??null,FILTER_VALIDATE_FLOAT);
        if($n===false || abs($n)>$limit)throw new InvalidArgumentException('地图坐标无效。');
        $coords[]=number_format($n,6,'.','');
    }
    $dims=[];
    foreach(['width'=>1024,'height'=>1024,'zoom'=>17] as $key=>$max){
        $n=filter_var($in[$key]??null,FILTER_VALIDATE_INT,['options'=>['min_range'=>$key==='zoom'?1:32,'max_range'=>$max]]);
        if($n===false)throw new InvalidArgumentException('地图尺寸或缩放级别无效。');
        $dims[]=$n;
    }
    atlas_static_image(['size'=>$dims[0].'*'.$dims[1],'zoom'=>$dims[2],'location'=>implode(',',$coords),'scale'=>1]);
}

function atlas_static_image(array $parameters): never {
    $key=$GLOBALS['platform_root_config']['maps']['amap_key']??'';
    if(!$key)throw new RuntimeException('高德静态地图服务未配置。');
    $ch=curl_init('https://restapi.amap.com/v3/staticmap?'.http_build_query($parameters+['key'=>$key]));
    curl_setopt_array($ch,[CURLOPT_CONNECTTIMEOUT=>4,CURLOPT_TIMEOUT=>10,CURLOPT_PROTOCOLS=>CURLPROTO_HTTPS,CURLOPT_RETURNTRANSFER=>true]);
    $bytes=curl_exec($ch);$status=curl_getinfo($ch,CURLINFO_HTTP_CODE);curl_close($ch);
    $mime=is_string($bytes)?(@getimagesizefromstring($bytes)['mime']??''):'';
    if($status!==200||!in_array($mime,['image/png','image/jpeg'],true))throw new RuntimeException('高德底图暂不可用，可从戳卡打开网点位置。');
    header('Content-Type: '.$mime);echo $bytes;exit;
}

