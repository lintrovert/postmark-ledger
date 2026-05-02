<?php
declare(strict_types=1);
require_once __DIR__.'/office-catalog.php';
require_once __DIR__.'/spb-areas.php';

function spb_catalog_search(array $input, string $file=SPB_DATABASE): array {
    $query=$input['query']??'';
    $page=$input['page']??1;
    $scope=$input['scope']??'all';
    if (!is_string($scope) || !is_string($query) || mb_strlen($query)>200 || !is_int($page) || $page<1 || $page>1000000) {
        throw new InvalidArgumentException('名录搜索内容或页码无效。');
    }
    $locations=spb_search_regions($scope);
    $result=['rows'=>[], 'has_more'=>false, 'count'=>0, 'matched'=>0, 'complete'=>false];
    if ($file===SPB_DATABASE) spb_install_directory();
    if (!is_file($file)) return $result;
    $db=new PDO('sqlite:'.$file,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,
        PDO::SQLITE_ATTR_OPEN_FLAGS=>PDO::SQLITE_OPEN_READONLY]);
    $db->exec('PRAGMA query_only=ON');
    $db->beginTransaction();
    $result['count']=(int)$db->query('SELECT COUNT(*) FROM offices')->fetchColumn();
    $version=(int)$db->query('PRAGMA user_version')->fetchColumn();
    $legacy=$version===0;
    $result['complete']=true;
    [$words,$places]=spb_keyword_parts($query);
    $conditions=[]; $params=[];
    $match=spb_fts_query($words);
    if ($match!=='' && $version>=11) {
        $conditions[]='id IN (SELECT o.id FROM office_fts JOIN offices o ON o.rowid=office_fts.rowid WHERE office_fts MATCH ?)';
        $params[]=$match;
    }
    foreach ($words as $word) {
        if (preg_match('/^\d{1,6}$/D',$word)) {
            $conditions[]='postal_code LIKE ?';$params[]=$word.'%';
        } else {
            $conditions[]="instr(lower(name||' '||region||' '||address),lower(?))>0";$params[]=$word;
        }
    }
    if ($locations) {
        $condition=str_starts_with($scope,'d:') ? 'region=?' : 'instr(region,?)=1';
        $conditions[]='('.implode(' OR ',array_fill(0,count($locations),$condition)).')';
        $params=array_merge($params,$locations);
    }
    $from=' FROM '.($legacy?'offices':'catalog').($conditions?' WHERE '.implode(' AND ',$conditions):'');
    if ($conditions) {
        $total=$db->prepare('SELECT COUNT(*)'.$from);
        $total->execute($params);
        $result['matched']=(int)$total->fetchColumn();
    } else $result['matched']=$result['count'];
    $fields=$legacy?"id,name,region,address,postal_code,0 AS revision,0 AS edited,'' AS source_path":'id,name,region,address,postal_code,revision,edited,source_path';
    $order=[];
    foreach ($places as $place) {
        $order[]='(instr(region,?)>0) DESC';$params[]=$place;
    }
    if ($words) {
        $keyword=end($words);
        $order[]='(name=?) DESC';$params[]=$keyword;
        $order[]='(instr(name,?)=1) DESC';$params[]=$keyword;
        $order[]='(instr(name,?)>0) DESC';$params[]=$keyword;
        $order[]='length(name)';
    }
    $order[]='region,name,id';
    $sql='SELECT '.$fields.$from.' ORDER BY '.implode(',',$order).' LIMIT 11 OFFSET '.(($page-1)*10);
    $stmt=$db->prepare($sql);
    $stmt->execute($params);
    $rows=$stmt->fetchAll(PDO::FETCH_ASSOC);
    $result['has_more']=count($rows)>10;
    $result['rows']=array_slice($rows,0,10);
    $db->commit();
    return $result;
}

/** Report the immediate subdivisions using the same boundaries as search. */
function spb_downloaded_areas(string $scope, string $file=SPB_DATABASE): array {
    $area=spb_area($scope);
    $parents=array_values(array_unique(array_merge(['all'],$area['parents'],[$scope])));
    $areas=spb_areas();
    $path=[];
    foreach ($parents as $id) {
        $name=$id==='all' ? '全国' : (isset($areas[$id]) ? $areas[$id]['name'] : spb_area($id)['label']);
        $labels=explode(' / ',$name);
        $path[]=['scope'=>$id,'name'=>end($labels)];
    }
    $children=[];
    if ($scope==='all') {
        foreach ($areas as $id=>$province) $children[(string)$id]=$province['name'];
    } elseif (isset($areas[$scope])) {
        foreach ($areas[$scope]['cities'] as $id=>$city) $children['c:'.$id]=$city['name'];
    } elseif (str_starts_with($scope,'c:')) {
        $city=substr($scope,2);
        foreach ($areas[substr($city,0,2).'0000']['cities'][$city]['districts'] as $id=>$name) {
            $children['d:'.$city.':'.$id]=((array)$name)[0];
        }
    }
    $result=['path'=>$path,'children'=>[]];
    if ($file===SPB_DATABASE) spb_install_directory();
    if (!$children || !is_file($file)) return $result;
    $db=new PDO('sqlite:'.$file,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,
        PDO::SQLITE_ATTR_OPEN_FLAGS=>PDO::SQLITE_OPEN_READONLY]);
    $locations=spb_search_regions($scope);
    $where=$locations?' WHERE '.implode(' OR ',array_fill(0,count($locations),'instr(region,?)=1')):'';
    $query=$db->prepare('SELECT region,COUNT(*) FROM offices'.$where.' GROUP BY region');
    $query->execute($locations);
    $groups=$query->fetchAll(PDO::FETCH_KEY_PAIR);
    foreach ($children as $id=>$name) {
        $id=(string)$id;
        $prefixes=spb_search_regions($id);
        $count=0;
        if (str_starts_with($id,'d:')) {
            foreach ($prefixes as $region) $count+=(int)($groups[$region]??0);
        } else {
            foreach ($groups as $region=>$n) {
                foreach ($prefixes as $prefix) {
                    if (str_starts_with((string)$region,$prefix)) { $count+=(int)$n; break; }
                }
            }
        }
        if ($count) $result['children'][]=['scope'=>$id,'name'=>$name,'count'=>$count];
    }
    return $result;
}
