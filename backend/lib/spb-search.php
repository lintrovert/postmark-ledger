<?php
declare(strict_types=1);

// Chinese names need substring matches, including one or two characters. Index each
// character at its own FTS position so a quoted phrase matches consecutive characters.
function spb_create_search_index(PDO $db): void {
    $db->exec("CREATE VIRTUAL TABLE office_fts USING fts5(body,postal,tokenize='unicode61',prefix='2 3 4 5');
        CREATE VIEW office_search_input AS SELECT o.rowid AS rid,o.id,
        COALESCE(e.name,o.name)||' '||o.region||' '||COALESCE(e.address,o.address) AS body,
        COALESCE(e.postal_code,o.postal_code) AS postal FROM offices o LEFT JOIN edits e ON e.id=o.id");
    $rows=$db->query('SELECT rid,body,postal FROM office_search_input');
    $insert=$db->prepare('INSERT INTO office_fts(rowid,body,postal) VALUES(?,?,?)');
    while ($row=$rows->fetch(PDO::FETCH_NUM)) {
        $insert->execute([$row[0],preg_replace('/(.)/us','$1 ',$row[1]),$row[2]]);
    }
    // SQL-only triggers also cover inserts and manual edits from other connections.
    $reindex=static fn(string $id): string => "INSERT OR REPLACE INTO office_fts(rowid,body,postal)
        SELECT rid,(WITH RECURSIVE offsets(i,n) AS (SELECT 1,length(body) UNION ALL SELECT i+1,n FROM offsets WHERE i<n)
        SELECT group_concat(substr(body,i,1),' ') FROM offsets),postal FROM office_search_input WHERE id=$id;";
    foreach (['offices','edits'] as $table) {
        foreach (['insert','update','delete'] as $event) {
            $sql='';
            if ($table==='offices' && $event!=='insert') $sql.='DELETE FROM office_fts WHERE rowid=OLD.rowid;';
            if ($table==='edits' && $event!=='insert') $sql.=$reindex('OLD.id');
            if ($event!=='delete') $sql.=$reindex('NEW.id');
            $db->exec("CREATE TRIGGER office_fts_{$table}_{$event} AFTER $event ON $table BEGIN $sql END");
        }
    }
}

function spb_keyword_parts(string $query): array {
    static $names=null;
    if ($names===null) {
        $names=[];
        $add=static function(string $name) use (&$names): void {
            $short=preg_replace('/(?:特别行政区|自治州|自治区|地区|省|市|区|县|盟|旗)$/u','',$name);
            foreach ([$short,$name] as $key) if (mb_strlen($key)>=2) $names[$key]=true;
        };
        foreach (spb_scopes() as $code=>$short) if ($code!=='all') $add($short);
        foreach (spb_areas() as $province) {
            $add($province['name']);
            foreach ($province['cities'] as $city) {
                $add($city['name']);
                foreach ($city['districts'] as $district) foreach ((array)$district as $name) $add($name);
            }
        }
    }
    $terms=[]; $places=[];
    $query=preg_replace('/(?<=\p{Han})(?=[0-9]{6}(?![0-9]))|(?<=[0-9]{6})(?=\p{Han})/u',' ',$query);
    foreach (preg_split('/[\s,，、]+/u',trim($query),-1,PREG_SPLIT_NO_EMPTY) as $word) {
        // Split recognized leading places, but keep street names such as 上海路 intact.
        while (preg_match('/^\p{Han}/u',$word)) {
            $prefix='';
            for ($n=mb_strlen($word)-1;$n>=2;$n--) {
                $part=mb_substr($word,0,$n);
                if (!isset($names[$part])) continue;
                $rest=mb_substr($word,$n);
                if (preg_match('/^(路|街|巷|弄|道|胡同|大道|大街|公路|邮政|邮局|支局)/u',$rest)) break;
                $prefix=$part;break;
            }
            if ($prefix==='') break;
            $places[]=$prefix;$terms[]=$prefix;$word=$rest;
        }
        if ($word!=='') $terms[]=$word;
    }
    foreach (array_slice($terms,0,-1) as $term) if (isset($names[$term])) $places[]=$term;
    return [array_values(array_unique($terms)),array_values(array_unique($places))];
}

function spb_fts_query(array $terms): string {
    $phrases=[];
    foreach ($terms as $term) {
        if (preg_match('/^\d{1,6}$/D',$term)) { $phrases[]='postal : "'.$term.'"*';continue; }
        preg_match_all('/[\p{L}\p{N}]+/u',$term,$runs);
        foreach ($runs[0] as $run) $phrases[]='body : "'.implode(' ',mb_str_split($run)).'"';
    }
    return implode(' AND ',$phrases);
}
