<?php
declare(strict_types=1);

function fixture_password(string $name): string
{
    static $passwords = [];
    return $passwords[$name] ??= 'A1' . bin2hex(random_bytes(18));
}
