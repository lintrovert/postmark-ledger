<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') { http_response_code(404); exit; }
[$script, $portFile, $messageFile] = $argv;
$server = stream_socket_server('tcp://127.0.0.1:0', $errno, $error);
if (!$server) { exit(1); }
file_put_contents($portFile, substr(strrchr(stream_socket_get_name($server, false), ':'), 1));
$client = stream_socket_accept($server, 10);
if (!$client) { fclose($server); exit(2); }
stream_set_timeout($client, 5);
fwrite($client, "220 localhost test SMTP\r\n");
$data = false; $message = '';
while (($line = fgets($client)) !== false) {
    if ($data) {
        if (rtrim($line, "\r\n") === '.') { file_put_contents($messageFile, $message); $data = false; fwrite($client, "250 Accepted\r\n"); }
        else { $message .= $line; }
        continue;
    }
    $verb = strtoupper(strtok($line, ' '));
    if ($verb === 'EHLO' || $verb === 'HELO') { fwrite($client, "250 localhost\r\n"); }
    elseif (trim($verb) === 'DATA') { $data = true; fwrite($client, "354 Send message\r\n"); }
    elseif (trim($verb) === 'QUIT') { fwrite($client, "221 Bye\r\n"); break; }
    else { fwrite($client, "250 OK\r\n"); }
}
fclose($client); fclose($server);
