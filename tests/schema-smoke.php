<?php
declare(strict_types=1);
require __DIR__ . '/../backend/lib/schema.php';
function schema_check(bool $ok, string $message): void { if (!$ok) throw new RuntimeException($message); }
function schema_connection(string $name): PDO {
    return new PDO('mysql:host=127.0.0.1;port=3306;dbname=' . $name . ';charset=utf8mb4', getenv('QSL_TEST_DB_USER') ?: 'root', getenv('QSL_TEST_DB_PASSWORD') ?: '', [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION]);
}
class SchemaDeniedPDO extends PDO {
    public string $deny = '';
    public int $ddlCalls = 0;
    public function exec(string $statement): int|false {
        if (preg_match('/^\s*(CREATE|ALTER)\b/i', $statement, $match)) {
            $this->ddlCalls++;
            if (strtoupper($match[1]) === $this->deny) throw new PDOException('Simulated DDL permission denial', 42000);
        }
        return parent::exec($statement);
    }
}
if (($argv[1] ?? '') === '--worker') {
    $name = $argv[2] ?? '';
    if (!preg_match('/^qsl_schema_test_[a-f0-9]{12}$/D', $name)) exit(2);
    ensure_qsl_schema(schema_connection($name), dirname(__DIR__)); exit(0);
}
$name = 'qsl_schema_test_' . bin2hex(random_bytes(6));
$root = sys_get_temp_dir() . '/' . $name;
$pdo = new PDO('mysql:host=127.0.0.1;port=3306;charset=utf8mb4', getenv('QSL_TEST_DB_USER') ?: 'root', getenv('QSL_TEST_DB_PASSWORD') ?: '', [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION]);
$workers = [];
try {
    $pdo->exec('CREATE DATABASE `' . $name . '` CHARACTER SET utf8mb4');
    $pdo->exec('USE `' . $name . '`');
    mkdir($root . '/database', 0700, true);
    copy(__DIR__ . '/../database/schema.sql', $root . '/database/schema.sql');
    try { ensure_qsl_schema($pdo, $root); throw new LogicException('Missing SQL accepted'); }
    catch (QslSchemaException $error) { schema_check(strpos($error->getMessage(), 'SQL') !== false, 'Missing-file message'); }
    schema_check((bool) $pdo->query("SHOW TABLES LIKE 'qsl_cards'")->fetchColumn(), 'Expected partial DDL');
    $pdo->exec("INSERT INTO qsl_cards(record_no,call_sign,sent_date,address,public_token) VALUES('KEEP','TEST','2026-10-31','private address','01234567890123456789012345678901')");
    $pdo->exec('ALTER TABLE qsl_cards DROP COLUMN incoming_card_received');
    $key = 'qsl-schema-' . substr(hash('sha256', $name), 0, 48);
    $stmt = $pdo->prepare('SELECT GET_LOCK(?, 1)'); $stmt->execute([$key]);
    for ($i = 0; $i < 2; $i++) {
        $process = proc_open([PHP_BINARY, __FILE__, '--worker', $name], [['pipe','r'], ['file',$root . '/worker-' . $i . '.log','a'], ['file',$root . '/worker-' . $i . '.log','a']], $pipes);
        schema_check(is_resource($process), 'Worker failed to start'); fclose($pipes[0]); $workers[] = $process;
    }
    usleep(150000);
    $stmt = $pdo->prepare('SELECT RELEASE_LOCK(?)'); $stmt->execute([$key]);
    foreach ($workers as $i => $worker) {
        $exit = proc_close($worker); unset($workers[$i]);
        schema_check($exit === 0, 'Concurrent worker failed: ' . file_get_contents($root . '/worker-' . $i . '.log'));
    }
    schema_check(qsl_schema_pending($pdo) === [], 'Incomplete migrations');
    schema_check((int) $pdo->query('SELECT COUNT(*) FROM qsl_cards')->fetchColumn() === 1, 'Existing card lost');
    schema_check($pdo->query('SELECT address FROM qsl_cards')->fetchColumn() === 'private address', 'Existing card changed');
    $pdo->exec("INSERT INTO qsl_owner_settings(id,return_address) VALUES(1,'Keep owner')");
    ensure_qsl_schema($pdo, $root); // No SQL files needed when already current.
    schema_check($pdo->query('SELECT return_address FROM qsl_owner_settings')->fetchColumn() === 'Keep owner', 'Setting overwritten');
    $pdo->exec('ALTER TABLE qsl_cards DROP COLUMN incoming_card_received');
    $pdo->beginTransaction();
    try { ensure_qsl_schema($pdo, dirname(__DIR__)); throw new LogicException('DDL allowed in transaction'); }
    catch (QslSchemaException $error) { schema_check($pdo->inTransaction(), 'Transaction implicitly committed'); }
    $pdo->rollBack();
    ensure_qsl_schema($pdo, dirname(__DIR__));
    $pdo->exec('CREATE TABLE TABLE_HRD_CONTACTS_V01(id INT)');
    $pdo->exec('DROP TABLE qsl_map_settings');
    try { ensure_qsl_schema($pdo, dirname(__DIR__)); throw new LogicException('Wavelog source accepted'); }
    catch (QslSchemaException $error) { schema_check(strpos($error->getMessage(), 'Wavelog') !== false, 'Wrong source error'); }
    schema_check(!$pdo->query("SHOW TABLES LIKE 'qsl_map_settings'")->fetchColumn(), 'Source guard performed DDL');
    $pdo->exec('DROP TABLE TABLE_HRD_CONTACTS_V01');
    ensure_qsl_schema($pdo, dirname(__DIR__));
    $pdo->exec('ALTER TABLE qsl_owner_settings DROP COLUMN return_address');
    try { ensure_qsl_schema($pdo, dirname(__DIR__)); throw new LogicException('Unknown structure repaired destructively'); }
    catch (QslSchemaException $error) { schema_check(strpos($error->getMessage(), '不兼容') !== false, 'Wrong incompatible message'); }
    $pdo->exec('ALTER TABLE qsl_owner_settings ADD COLUMN return_address TEXT NOT NULL');
    $limited = new SchemaDeniedPDO('mysql:host=127.0.0.1;dbname=' . $name, getenv('QSL_TEST_DB_USER') ?: 'root', getenv('QSL_TEST_DB_PASSWORD') ?: '', [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION]);
    $limited->deny = 'CREATE';
    ensure_qsl_schema($limited, dirname(__DIR__));
    schema_check($limited->ddlCalls === 0, 'Current schema still needs DDL');
    $pdo->exec('DROP TABLE qsl_map_settings');
    try { ensure_qsl_schema($limited, dirname(__DIR__)); throw new LogicException('Missing CREATE allowed'); }
    catch (QslSchemaException $error) { schema_check(strpos($error->getMessage(), 'CREATE / ALTER') !== false, 'Permission error missing'); }
    $limited->deny = ''; ensure_qsl_schema($limited, dirname(__DIR__));
    $pdo->exec('ALTER TABLE qsl_cards DROP COLUMN incoming_card_received');
    $limited->deny = 'ALTER';
    try { ensure_qsl_schema($limited, dirname(__DIR__)); throw new LogicException('Missing ALTER allowed'); }
    catch (QslSchemaException $error) { schema_check(strpos($error->getMessage(), 'CREATE / ALTER') !== false, 'ALTER error missing'); }
    $limited->deny = ''; ensure_qsl_schema($limited, dirname(__DIR__));
    echo "PASS: automatic tables, old field, partial-failure retry, concurrent migrations, idempotence, data preservation, transaction guard, Wavelog guard, incompatible schema, simulated DDL denial/recovery. Temporary local database only.\n";
} finally {
    foreach ($workers as $worker) { if (is_resource($worker)) { proc_terminate($worker); proc_close($worker); } }
    $pdo->exec('DROP DATABASE IF EXISTS `' . $name . '`');
    if (is_dir($root) && strpos(realpath($root), realpath(sys_get_temp_dir()) . DIRECTORY_SEPARATOR . 'qsl_schema_test_') === 0) {
        $iterator = new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root, FilesystemIterator::SKIP_DOTS), RecursiveIteratorIterator::CHILD_FIRST);
        foreach ($iterator as $item) { $item->isDir() ? rmdir($item->getPathname()) : unlink($item->getPathname()); }
        rmdir($root);
    }
}
