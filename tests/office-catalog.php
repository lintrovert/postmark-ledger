<?php
declare(strict_types=1);
require __DIR__.'/../backend/lib/postmark-spb.php';

function catalog_check(bool $ok,string $message): void {
    if (!$ok) throw new RuntimeException($message);
}
$dir=sys_get_temp_dir().'/postal-fixture-'.bin2hex(random_bytes(12));
mkdir($dir,0700);
$file=$dir.'/offices.sqlite';
try {
    spb_install_directory($file);
    $db=new PDO('sqlite:'.$file,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
    catalog_check((int)$db->query('SELECT COUNT(*) FROM offices')->fetchColumn()===54653,'Office count');
    catalog_check((int)$db->query("SELECT COUNT(*) FROM offices WHERE postal_code LIKE '0%'")->fetchColumn()===5437,'Leading zeros');
    $row=spb_catalog_search(['query'=>'南昌上海路','scope'=>'c:360100'],$file)['rows'][0]??null;
    catalog_check($row!==null && str_contains($row['region'],'南昌'),'Regional keyword search');
    $edit=$row;
    $edit['name']='用于验证检索的网点';
    $edit['postal_code']='001234';
    spb_edit_office($db,['action'=>'edit']+$edit);
    spb_install_directory($file);
    catalog_check(spb_catalog_search(['query'=>'用于验证检索'],$file)['matched']===1,'Edited name index');
    $updated=spb_catalog_search(['query'=>'001234','scope'=>'c:360100'],$file)['rows'];
    catalog_check(in_array($row['id'],array_column($updated,'id'),true),'Edited postal index');
    try { spb_edit_office($db,['action'=>'restore']+$row); throw new RuntimeException('Stale revision accepted'); } catch (DomainException $expected) {}
    $edit['revision']++;
    spb_edit_office($db,['action'=>'restore']+$edit);
    catalog_check(spb_catalog_search(['query'=>'用于验证检索'],$file)['matched']===0,'Restore');
    catalog_check((bool)spb_downloaded_areas('c:360100',$file)['children'],'Districts');
    echo "Office directory checks passed.\n";
} finally {
    unset($expected,$db);
    foreach (glob($file.'*') as $path) unlink($path);
    rmdir($dir);
}
