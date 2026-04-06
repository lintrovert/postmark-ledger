<?php
declare(strict_types=1);
require_once __DIR__.'/credential-vault.php';
function migration_atomic_write(string $path,#[SensitiveParameter] string $content): void {
    $temp=dirname($path).'/.credential-stage-'.bin2hex(random_bytes(12)).'.php';$file=@fopen($temp,'x');
    if(!$file)throw new RuntimeException('CANNOT_STAGE_CONFIG');
    try{if(fwrite($file,$content)!==strlen($content)||!fflush($file))throw new RuntimeException('CONFIG_WRITE_FAILED');}finally{fclose($file);}
    @chmod($temp,0600);
    if(!@rename($temp,$path)){@unlink($temp);throw new RuntimeException('CONFIG_REPLACE_FAILED');}
    if(function_exists('opcache_invalidate'))opcache_invalidate($path,true);
}
function migration_config_code(string $path,string $root,#[SensitiveParameter] array $config,bool $partial=false): string {
    $relative=str_replace('\\','/',substr($path,strlen($root)+1));$owner='config:'.$relative;
    $payload=$config;$envelope=vault_seal($owner,$payload,$root);
    if(vault_open($owner,$envelope,null,$root)!==$payload)throw new RuntimeException('CONFIG_ROUNDTRIP_FAILED');
    $backend=dirname($path)===$root.DIRECTORY_SEPARATOR.'backend'||dirname($path)===$root.'/backend';
    return migration_config_wrapper($owner,$envelope,$backend);
}
function migration_config_wrapper(string $owner,#[SensitiveParameter] string $envelope,bool $backend): string {
    $lib=$backend?"__DIR__.'/lib/credential-vault.php'":"__DIR__.'/../lib/credential-vault.php'";
    $open='vault_open('.var_export($owner,true).','.var_export($envelope,true).',null,'.($backend?'dirname(__DIR__)':'dirname(__DIR__,2)').')';
    $return=$open;
    return "<?php\ndeclare(strict_types=1);\nif(!function_exists('vault_open'))require_once ".$lib.";\nreturn ".$return.";\n";
}
