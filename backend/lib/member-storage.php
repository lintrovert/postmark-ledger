<?php
declare(strict_types=1);

// The stored marker distinguishes new accounts from historical dedicated schemas.
function member_storage_matches(string $id, ?string $storage): bool {
    return preg_match('/^[a-f0-9]{32}$/D', $id) === 1
        && ($storage === 'member_'.$id || $storage === 'postmark_u_'.$id);
}

function member_table_prefix(string $storage): string {
    if (!preg_match('/^member_([a-f0-9]{32})$/D', $storage, $match)) return '';
    // Encode all 128 ID bits. Leave room under MySQL's identifier limit for FK names.
    $bits = '';
    foreach (str_split($match[1]) as $digit) $bits .= str_pad(decbin(hexdec($digit)), 4, '0', STR_PAD_LEFT);
    $alphabet = 'abcdefghijklmnopqrstuvwxyz234567';
    $prefix = 'u_';
    foreach (str_split(str_pad($bits, 130, '0'), 5) as $group) $prefix .= $alphabet[bindec($group)];
    return $prefix.'_';
}

function member_qualified_table(string $storage, string $table): string {
    $prefix = member_table_prefix($storage);
    $database = $prefix === '' ? $storage : $GLOBALS['platform_root_config']['db']['database'];
    if (!preg_match('/^[a-zA-Z0-9_]{1,64}$/D', $database) || !preg_match('/^[a-z_]+$/D', $table)) throw new LogicException('Invalid table reference');
    return chr(96).$database.chr(96).'.'.chr(96).$prefix.$table.chr(96);
}

// All application SQL uses schema-manifest names. A fully qualified reference
// is explicitly addressing shared platform data and keeps its original name.
final class MemberPDO extends PDO {
    private string $prefix = '';
    public function scope(string $storage): void { $this->prefix = member_table_prefix($storage); }
    public function prefix(): string { return $this->prefix; }

    private function scopedSql(string $sql): string {
        if ($this->prefix === '') return $sql;
        static $names;
        if ($names === null) {
            $names = ['fk_admin_session_details'=>true];
            foreach (qsl_schema_manifest() as $tables) $names += array_fill_keys(array_keys($tables), true);
        }
        // Consume literals, comments and qualified references before bare identifiers.
        $pattern = <<<'REGEX'
~'(?:\\.|''|[^'\\])*'|"(?:\\.|""|[^"\\])*"|/\*.*?\*/|(?:--[ \t]|\#)[^\r\n]*|(?:\x60[\w$]+\x60|[\w$]+)\s*\.\s*(?:\x60[\w$]+\x60|[\w$]+)|\x60[\w$]+\x60|[\w$]+~s
REGEX;
        return preg_replace_callback($pattern, function($m) use ($names) {
            $token = $m[0];
            $name = trim($token, chr(96));
            // table.column also occurs in upserts, but schema.table stays qualified.
            if (str_contains($name,'.') && preg_match('/^(\w+)(\s*\.\s*\w+)$/D',$token,$pair) && isset($names[$pair[1]])) return $this->prefix.$token;
            return isset($names[$name]) ? chr(96).$this->prefix.$name.chr(96) : $token;
        }, $sql);
    }
    public function prepare(string $query, array $options=[]): PDOStatement|false {
        return parent::prepare($this->scopedSql($query), $options);
    }
    public function exec(string $statement): int|false { return parent::exec($this->scopedSql($statement)); }
    public function query(string $query, ?int $fetchMode=null, mixed ...$args): PDOStatement|false {
        $sql = $this->scopedSql($query);
        return $fetchMode === null ? parent::query($sql) : parent::query($sql,$fetchMode,...$args);
    }
}

function member_connection(array $root, string $storage): MemberPDO {
    $db = member_table_prefix($storage) === '' ? $storage : $root['database'];
    $pdo = new MemberPDO(sprintf('mysql:host=%s;port=%d;dbname=%s;charset=utf8mb4', $root['host'], $root['port'], $db),
        $root['username'], $root['password'], [PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION, PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC, PDO::ATTR_EMULATE_PREPARES=>false]);
    $pdo->scope($storage);
    return $pdo;
}
