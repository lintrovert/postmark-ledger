<?php
declare(strict_types=1);
require_once __DIR__ . '/fixture-password.php';

require __DIR__.'/vault-fixture.php';
$root=sys_get_temp_dir().'/qsl_vault_test_'.bin2hex(random_bytes(6));
mkdir($root.'/backend/lib',0700,true);copy_vault_fixture($root);
file_put_contents($root.'/backend/tenant-config/.vault-runtime.php','<?php return '.var_export(base64_encode(random_bytes(32)),true).';');
require $root.'/backend/lib/key-integrity.php';require $root.'/backend/lib/credential-vault.php';
require __DIR__.'/../backend/lib/wavelog.php';
$count=0;
function vault_check(bool $ok,string $why): void {global $count;$count++;if(!$ok)throw new RuntimeException($why);}
function vault_reject(callable $f,string $why): void {try{$f();}catch(Throwable $e){vault_check(true,$why);return;}throw new RuntimeException($why);}
try{
 qsl_guard_startup($root);vault_check(strlen(vault_key_id())===64,'Pinned key');
 vault_check(wavelog_scoped_query(['station_ids'=>[1,2]],'qso',['station_id'=>'999'])['station_id']==='1,2','Request scope cannot be overridden');
 vault_check(wavelog_scoped_query(['station_ids'=>[1]],'confirmation',[])['station_id']==='1','Confirmation scope enforced');
 vault_reject(fn()=>wavelog_scoped_query(['station_ids'=>[]],'qso',[]),'Empty scope accepted');
 wavelog_assert_scope([1,2],[['station_id'=>1],['station_id'=>2]]);
 vault_reject(fn()=>wavelog_assert_scope([1],[['station_id'=>2]]),'Out-of-scope response accepted');
 vault_reject(fn()=>wavelog_assert_scope([1],[['id'=>2]]),'Unscoped response accepted');
 $data=['database'=>['password'=>fixture_password('database')],'token'=>fixture_password('vault-token')];$sealed=vault_seal('owner-a',$data);
 vault_check(!str_contains($sealed,$data['database']['password'])&&!str_contains($sealed,$data['token']),'Ciphertext only');
 vault_check(vault_open('owner-a',$sealed)===$data,'Runtime round trip');
 vault_reject(fn()=>vault_open('owner-b',$sealed),'Cross-owner envelope accepted');
 $e=json_decode($sealed,true);$e['owner']='owner-b';vault_reject(fn()=>vault_open('owner-b',json_encode($e)),'Owner substitution accepted');
 $e=json_decode($sealed,true);$e['kid']=str_repeat('0',64);vault_reject(fn()=>vault_open('owner-a',json_encode($e)),'Key substitution accepted');
 foreach(['payload','runtime'] as $field){$e=json_decode($sealed,true);$raw=base64_decode($e[$field]);$raw[30]=chr(ord($raw[30])^1);$e[$field]=base64_encode($raw);vault_reject(fn()=>vault_open('owner-a',json_encode($e)),'Tampered '.$field);}
 vault_check(strlen(base64_decode(json_decode($sealed,true)['recovery']))===256,'RSA recovery wrapped key length');
 $pem=$root.'/backend/tenant-config/super-public.pem';$ssh=$root.'/backend/tenant-config/super-public.ssh';
 $originalPem=file_get_contents($pem);$originalSsh=file_get_contents($ssh);
 file_put_contents($ssh,str_replace('skey-8apqqd83','modified',$originalSsh));vault_reject(fn()=>qsl_key_integrity($root),'SSH tamper');file_put_contents($ssh,$originalSsh);
 file_put_contents($pem,str_replace('MIIBIj','NIIBIj',$originalPem));vault_reject(fn()=>qsl_key_integrity($root),'PEM startup tamper');vault_reject(fn()=>vault_seal('owner-a',$data),'Independent encrypt guard');vault_reject(fn()=>vault_open('owner-a',$sealed),'Independent decrypt guard');file_put_contents($pem,$originalPem);
 unlink($pem);vault_reject(fn()=>qsl_key_integrity($root),'Missing key accepted');file_put_contents($pem,$originalPem);
 $wrong=openssl_pkey_new(['private_key_bits'=>2048,'private_key_type'=>OPENSSL_KEYTYPE_RSA]);openssl_pkey_export($wrong,$private);
 vault_reject(fn()=>vault_open('owner-a',$sealed,$private),'Wrong offline private key accepted');
 echo "PASS: $count key pin, separate crypto guards, ciphertext, owner/key binding, AES-GCM tamper, missing/modified key and wrong private key checks. Production key unchanged.\n";
}finally{if(is_dir($root)&&str_starts_with(realpath($root),realpath(sys_get_temp_dir()).DIRECTORY_SEPARATOR.'qsl_vault_test_')){foreach(new RecursiveIteratorIterator(new RecursiveDirectoryIterator($root,FilesystemIterator::SKIP_DOTS),RecursiveIteratorIterator::CHILD_FIRST)as$f)$f->isDir()?rmdir($f->getPathname()):unlink($f->getPathname());rmdir($root);}}
