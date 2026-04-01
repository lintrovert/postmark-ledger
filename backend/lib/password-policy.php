<?php
declare(strict_types=1);

const QSL_PASSWORD_RULE = '密码至少 8 位，且包含大写字母、小写字母、数字、符号中的任意两类，最多 72 字节。';

function qsl_password_valid(mixed $password): bool
{
    if (!is_string($password) || strlen($password) > 72 || !preg_match('//u', $password) || preg_match('/\p{C}/u', $password)) return false;
    if (preg_match_all('/./us', $password) < 8) return false;
    $classes = 0;
    foreach (['/\p{Lu}/u', '/\p{Ll}/u', '/\p{Nd}/u', '/[\p{P}\p{S}]/u'] as $pattern) $classes += (int) preg_match($pattern, $password);
    return $classes >= 2;
}
