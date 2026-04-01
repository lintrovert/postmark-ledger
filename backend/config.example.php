<?php

return [
    'db' => [
        'host' => '127.0.0.1',
        'port' => 3306,
        'database' => 'postmark_manager',
        'username' => 'postmark_user',
        'password' => '',
        'charset' => 'utf8mb4',
    ],
    'app' => [
        'product' => 'postmark',
        'local_only' => true,
        'admin_email' => '',
        'site_name' => '求戳信管理系统',
        'timezone' => 'Asia/Hong_Kong',
        'cors_allowed_origins' => ['*'],
        'admin_token' => '',
    ],
    'notifications' => ['enabled' => false],
    'mail' => [
        'enabled' => false,
        'transport' => 'smtp',
        'host' => '',
        'port' => 587,
        'encryption' => 'tls',
        'auth' => true,
        'username' => '',
        'password' => '',
        'from_address' => '',
        'from_name' => '求戳信管理系统',
        'reply_to' => '',
        'timeout' => 15,
    ],
];
