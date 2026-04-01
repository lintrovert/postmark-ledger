<?php
function copy_vault_fixture(string $root): void {
    $dir=$root.'/backend/tenant-config';if(!is_dir($dir))mkdir($dir,0700,true);
    foreach(['super-public.ssh','super-public.pem'] as $name)copy(__DIR__.'/../backend/tenant-config/'.$name,$dir.'/'.$name);
    foreach(['key-integrity.php','credential-vault.php','secure-config.php','operations-lock.php','http-security.php','password-policy.php','local-cache.php'] as $name)copy(__DIR__.'/../backend/lib/'.$name,$root.'/backend/lib/'.$name);
}
