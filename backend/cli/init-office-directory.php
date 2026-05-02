<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit(1);
require_once __DIR__.'/../lib/office-catalog.php';
spb_install_directory();
echo "邮局地址簿已就绪。\n";
