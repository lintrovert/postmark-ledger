<?php
require_once __DIR__.'/backend/lib/http-security.php';
qsl_security_headers();
require_once __DIR__.'/backend/lib/key-integrity.php';
qsl_guard_startup(__DIR__);
header('Cache-Control: no-store');
header('Location: ' . (file_exists(__DIR__ . '/backend/config.php') ? 'frontend/index.html' : 'install.php'));
exit;
