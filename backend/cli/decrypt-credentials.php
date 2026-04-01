<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
require __DIR__.'/../lib/key-integrity.php';require __DIR__.'/../lib/credential-vault.php';
qsl_guard_startup(dirname(__DIR__,2));
if($argc!==4){fwrite(STDERR,"Usage: php decrypt-credentials.php encrypted.json offline-private.pem new-output.json\n");exit(1);}
try{
    $web=strtolower(str_replace('\\','/',realpath(dirname(__DIR__,2)))).'/';
    $parent=realpath(dirname($argv[3]));$privatePath=realpath($argv[2]);
    if(!$parent||!$privatePath||str_starts_with(strtolower(str_replace('\\','/',$parent)).'/',$web)||str_starts_with(strtolower(str_replace('\\','/',$privatePath)),$web))throw new RuntimeException('Private key and decrypted output must stay outside the web root');
    $bundle=json_decode(file_get_contents($argv[1]),true,32,JSON_THROW_ON_ERROR);
    $private=file_get_contents($argv[2]);$rows=[];
    if(($bundle['v']??null)===1&&($bundle['owner']??'')==='migration-backup')$rows=vault_open('migration-backup',json_encode($bundle,JSON_THROW_ON_ERROR),$private);
    else {
        if(($bundle['format']??'')!=='qsl-vault-v1'||($bundle['key_id']??'')!==vault_key_id())throw new RuntimeException('Invalid export or key identity');
        foreach($bundle['records'] as $record)$rows[]=['owner'=>$record['owner'],'mode'=>$record['mode'],'credentials'=>vault_open($record['owner'],json_encode($record['envelope'],JSON_THROW_ON_ERROR),$private)];
    }
    $output=@fopen($argv[3],'x');if(!$output)throw new RuntimeException('Output exists or is not writable');@chmod($argv[3],0600);
    $json=json_encode($rows,JSON_PRETTY_PRINT|JSON_UNESCAPED_SLASHES|JSON_THROW_ON_ERROR);if(fwrite($output,$json)!==strlen($json))throw new RuntimeException('Output write incomplete');fclose($output);
    echo "Credentials decrypted to the new local output file. Keep it outside the web root and protect access.\n";
}catch(Throwable $e){fwrite(STDERR,"Decryption failed. Check export, matching PEM private key, key integrity and output path. No private key is persisted.\n");exit(1);}
