<?php
declare(strict_types=1);

const POSTMARK_SESSION_COOKIE = 'postmark_browser_session';
const POSTMARK_IDLE_SECONDS = 3600;
const POSTMARK_REMEMBER_SECONDS = 30 * 86400;

function browser_session_id(string $credential): string
{
    $tenant = strpos($credential, '.') === false ? '' : substr($credential, 0, 33);
    return $tenant . 'browser-' . substr(hash('sha256', $credential), 0, 32);
}

function browser_request_token(string $header): string
{
    if (!preg_match('/^(?:[a-f0-9]{32}\.)?browser-[a-f0-9]{32}$/D', $header)) return $header;
    $credential = $_COOKIE[POSTMARK_SESSION_COOKIE] ?? '';
    if (!is_string($credential) || !preg_match('/^(?:[a-f0-9]{32}\.)?[a-f0-9]{64}$/D', $credential)) return '';
    if (!hash_equals(browser_session_id($credential), $header)) return '';
    $GLOBALS['postmark_cookie_authenticated'] = true;
    return $credential;
}

function browser_session_cookie(string $credential, int $expires): void
{
    setcookie(POSTMARK_SESSION_COOKIE, $credential, [
        'expires' => $expires, 'path' => '/api/',
        'secure' => !empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off',
        'httponly' => true, 'samesite' => 'Strict',
    ]);
}
