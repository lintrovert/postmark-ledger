<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit(1);
$root = dirname(__DIR__, 2);
require_once $root.'/backend/lib/key-integrity.php';
require_once $root.'/backend/lib/operations-lock.php';
require_once $root.'/backend/lib/secure-config.php';
try {
    qsl_guard_startup($root);
    $key = trim((string)fgets(STDIN));
    if (!preg_match('/^[a-f0-9]{32}$/iD', $key)) throw new InvalidArgumentException('INVALID_MAP_KEY');
    $lock = new QslOperationsLock($root, true);
    $path = $root.'/backend/config.php';
    if (!is_file($path) || !is_file($root.'/backend/install.lock')) throw new RuntimeException('INSTALL_REQUIRED');
    $config = require $path;
    $config['maps']['amap_key'] = $key;
    migration_atomic_write($path, migration_config_code($path, $root, $config));
    echo "Map configuration saved.\n";
} catch (Throwable $e) {
    fwrite(STDERR, "Map configuration could not be saved. Check the key, installation and maintenance lock.\n");
    exit(1);
}
