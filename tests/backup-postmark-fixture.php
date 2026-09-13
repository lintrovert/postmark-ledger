<?php
declare(strict_types=1);

function backup_seed_postmark(PDO $pdo,string $participant,string $binary,string $text): void {
    $pdo->prepare("INSERT INTO postmark_atlas_reviews(id,stamp_id,revision,actor,review_source,decision,created_at) VALUES(1,?,2,'root','manual','reject',UTC_TIMESTAMP())")->execute([bin2hex(random_bytes(16))]);
    $pdo->exec("INSERT INTO postmark_atlas_review_notes(review_id,reason_code) VALUES(1,'office')");
    $letter=$pdo->prepare('INSERT INTO postmark_letters(id,letter_no,record_kind,institution_name,address,requested_postmark,sent_date,returned_date,return_address,notes,visitor_message,public_token) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)');
    $letter->execute([1,'PM-TEST-1','postmark','测试邮局',$text,'纪念戳','2026-11-01','2026-11-10',$text,'','',''.bin2hex(random_bytes(16))]);
    $letter->execute([2,'PC-TEST-2','postcard','测试收件人',$text,'',null,null,$text,'','',bin2hex(random_bytes(16))]);
    $letter->execute([3,'PM-TEST-3','postmark','另一邮局',$text,'风景戳','2026-11-02','2026-11-11',$text,'','',bin2hex(random_bytes(16))]);
    $pdo->prepare('INSERT INTO postmark_images(letter_id,image_data,thumbnail,width,height) VALUES(1,?,?,400,300)')->execute([$binary,substr($binary,0,256)]);
    $pdo->exec("INSERT INTO postmark_settings(id,mail_enabled,bilingual) VALUES(1,0,1)");
    $pdo->exec("INSERT INTO postmark_mail_templates(record_kind,language,subject,body) VALUES('pool_return','zh','回收通知','已核对 {letter_no}'),('postcard','zh','明信片通知','请扫码签收')");
    $pdo->exec("INSERT INTO postmark_pool_plans(letter_id,expected_send_date,code_date,inventory_closed,codes_printed,contact_enabled,contact_phone) VALUES(1,'2026-11-20','2026-11-01',1,1,0,'保密联系方式'),(3,'2026-11-20','2026-11-02',1,1,0,'')");
    $pdo->exec("INSERT INTO postmark_pool_items(id,letter_id,name,stamp_name,mailing_mode,quantity) VALUES(1,1,'戳卡','纪念戳','enclosed',2),(2,1,'明信片','纪念戳','direct',1),(3,3,'信封','风景戳','enclosed',1)");
    $member=$pdo->prepare('INSERT INTO postmark_pool_members(id,letter_id,participant_id,email,display_name,return_address) VALUES(?,?,?,\'participant@example.test\',\'参与人甲\',?)');
    $member->execute([1,1,$participant,$text]);$member->execute([2,3,$participant,$text]);
    $pdo->exec('INSERT INTO postmark_pool_allocations(member_id,item_id,quantity) VALUES(1,1,2),(1,2,1),(2,3,1)');
    $pdo->exec("INSERT INTO postmark_pool_notices(member_id,email,subject,body,status,attempts,sent_at) VALUES(1,'participant@example.test','固定通知快照','收到两件，缺失一件，预计十一月二十日寄回','sent',1,'2026-11-12 00:00:00')");
    $pdo->exec("INSERT INTO postmark_unit_sequences(prefix,next_number) VALUES('20261101-纪念-戳卡',1),('20261101-纪念-明信片',1),('20261102-纪念-信封',1)");
    $unit=$pdo->prepare('INSERT INTO postmark_units(id,letter_id,item_id,member_id,code,public_token,received_date,origin_status,recipient_status,delivered_date) VALUES(?,?,?,?,?,?,?,?,?,?)');
    $unit->execute([1,1,1,1,'20261101-纪念-戳卡-1',bin2hex(random_bytes(16)),'2026-11-10','received','received','2026-11-16']);
    $unit->execute([2,1,1,1,'20261101-纪念-戳卡-3',bin2hex(random_bytes(16)),null,'pending','pending',null]);
    $unit->execute([3,1,2,1,'20261101-纪念-明信片-1',bin2hex(random_bytes(16)),null,'pending','received','2026-11-08']);
    $unit->execute([4,3,3,2,'20261102-纪念-信封-1',bin2hex(random_bytes(16)),'2026-11-11','received','pending',null]);
    $pdo->exec("INSERT INTO postmark_unit_messages(letter_id,unit_id,message) VALUES(1,1,'包裹留言，保留换行和中文')");
    $pdo->exec("INSERT INTO postmark_unit_events(id,unit_id,stage,status,event_date,actor,deleted) VALUES(1,1,'origin','received','2026-11-10','root',0),(2,1,'recipient','received','2026-11-16','root',0),(3,1,'recipient','damaged','2026-11-16','root',1),(4,3,'recipient','received','2026-11-08','root',0),(5,4,'origin','received','2026-11-11','root',0)");
    $pdo->exec("INSERT INTO postmark_unit_event_audit(event_id,actor,action,old_value,new_value) VALUES(3,'root','create','','{\"status\":\"damaged\"}'),(3,'root','revoke','{\"status\":\"damaged\"}','{\"deleted\":true}')");
    $pdo->prepare("INSERT INTO postmark_dispatch_batches(id,batch_no,participant_id,display_name,email,return_address,status,sent_date,tracking_number,public_token) VALUES(1,'RT-TEST-1',?,'参与人甲','participant@example.test',?,'sent','2026-11-15','TEST-TRACKING',?)")->execute([$participant,$text,bin2hex(random_bytes(16))]);
    $pdo->exec('INSERT INTO postmark_dispatch_entries(unit_id,batch_id) VALUES(1,1),(4,1)');
    foreach (['postmark_tracking_cache'=>'letter_id','postmark_return_tracking'=>'letter_id','postmark_batch_tracking'=>'batch_id'] as $table=>$key) {
        $pdo->prepare("INSERT INTO $table($key,fingerprint,attempted,updated,result,last_error) VALUES(1,?,200,180,?,'quota')")->execute([hash('sha256',$table),json_encode(['status'=>'运输中','events'=>[['description'=>$table]]],JSON_THROW_ON_ERROR)]);
    }
    $pdo->exec('ALTER TABLE postmark_letters AUTO_INCREMENT=1000');
}

function backup_postmark_snapshot(PDO $pdo,array $databases): array {
    $result=[];
    foreach($databases as $database){
        backup_select_storage($pdo,$databases[0],$database);
        foreach(backup_tables() as $table)if(str_starts_with($table,'postmark_')){
            $hashes=[];
            foreach($pdo->query('SELECT * FROM '.backup_identifier($table)) as $row){ksort($row);$hashes[]=hash('sha256',serialize($row));}
            sort($hashes);$result[$database][$table]=$hashes;
        }
    }
    return $result;
}
