<?php
declare(strict_types=1);

require_once __DIR__.'/member-storage.php';

class QslSchemaException extends RuntimeException {}

function qsl_schema_manifest(): array
{
    return [
        'rate-limits.sql'=>['postmark_request_limits'=>'client_hash,window_start,attempts'],
        'platform-audit.sql'=>['qsl_platform_audit'=>'id,actor,action,target,details,created_at'],
        'security-events.sql'=>['admin_security_events'=>'id,install_version,event,affected_count,created_at'],
        'recovery-directory.sql'=>['qsl_recovery_directory'=>'owner,email_hash,install_version','qsl_recovery_directory_state'=>'id,install_version'],
        'email-verification.sql'=>['admin_email_verifications'=>'install_version,verified_email_hash,verified_at,challenge_email_hash,challenge_auth_version,challenge_hash,expires_at,failures,sent_at,window_start,sends'],
        'password-recovery.sql'=>['qsl_password_resets'=>'owner,install_version,auth_version,email_hash,token_hash,expires_at,failures,requested_at,window_start,requests','qsl_recovery_mail'=>'owner,kind,install_version,auth_version,email_hash,token_hash,envelope,expires_at,next_attempt,attempts','qsl_recovery_limits'=>'client_hash,window_start,attempts'],
        'platform.sql' => ['qsl_platform_users'=>'id,username,password_hash,email,display_name,status,can_invite,ban_until,permissions,database_name,install_version,created_at,approved_at','qsl_platform_invites'=>'token_hash,issuer,expires_at,used_by,revoked,created_at,code_cipher,banned,deleted','qsl_platform_settings'=>'id,registration_open,invites_enabled,invite_days,site_url'],
        'auth.sql' => ['admin_sessions' => 'token_hash,auth_version,expires_at,idle_timeout', 'admin_login_attempts' => 'client_hash,failures,blocked_until', 'qsl_admin_accounts' => 'install_version,password_hash,email,auth_version,updated_at', 'admin_session_details' => 'token_hash,created_at,last_seen_at,user_agent'],
        'settings.sql' => ['qsl_owner_settings' => 'id,return_address,updated_at'],
        'appearance.sql' => ['qsl_appearance_settings'=>'id,copyright_text,icp_number,police_number,police_url'],
        'postmark.sql'=>['postmark_letters'=>'id,letter_no,record_kind,postcard_subject,institution_name,recipient_name,postal_code,address,requested_postmark,postmark_date,sent_date,delivered_date,returned_date,return_carrier,mail_language,outbound_carrier,tracking_number,return_tracking_number,return_address,notification_email,notes,visitor_message,public_token,revision,created_at,updated_at','postmark_images'=>'id,letter_id,image_data,thumbnail,width,height,created_at','postmark_mail_templates'=>'record_kind,language,subject,body','postmark_notifications'=>'letter_id,email,language,subject,body,status,attempts,last_error,attempted_at,sent_at','postmark_settings'=>'id,mail_enabled,bilingual'],
        'pooling.sql'=>['postmark_pool_identities'=>'id,email,claimed_owner,created_at','postmark_pool_shares'=>'owner,letter_id,participant_id,payload,updated_at','postmark_pool_plans'=>'letter_id,expected_send_date,code_date,stamp_type,stamp_number,contact_enabled,contact_wechat,contact_phone,contact_address,inventory_closed,codes_printed','postmark_pool_items'=>'id,letter_id,name,stamp_name,stamp_number,mailing_mode,quantity,received_quantity','postmark_pool_members'=>'mail_language,id,letter_id,participant_id,email,display_name,return_address','postmark_pool_allocations'=>'member_id,item_id,quantity','postmark_pool_notices'=>'mail_language,member_id,email,subject,body,status,attempts,last_error,attempted_at,sent_at','postmark_unit_sequences'=>'prefix,next_number','postmark_units'=>'id,letter_id,item_id,member_id,code,public_token,received_date,origin_status,recipient_status,delivered_date','postmark_unit_messages'=>'id,letter_id,unit_id,message,created_at','postmark_unit_events'=>'id,unit_id,stage,status,event_date,actor,deleted,created_at','postmark_unit_event_audit'=>'id,event_id,actor,action,old_value,new_value,created_at'],
        'tracking.sql'=>['postmark_tracking_settings'=>'id,provider,auto_enabled,participant_refresh,interval_minutes,plain_prefixes,credentials','postmark_tracking_cache'=>'letter_id,fingerprint,attempted,updated,delivered,result,last_error'],
        'dispatch.sql'=>['postmark_dispatch_batches'=>'id,carrier,batch_no,participant_id,display_name,email,return_address,status,sent_date,tracking_number,revision,public_token,delivered_date,created_at','postmark_dispatch_entries'=>'unit_id,batch_id'],
        'tracking-legs.sql'=>['postmark_return_tracking'=>'letter_id,fingerprint,attempted,updated,delivered,result,last_error','postmark_batch_tracking'=>'batch_id,fingerprint,attempted,updated,delivered,result,last_error'],
        'workdesk.sql'=>['postmark_office_presets'=>'id,office_key,name,address,postal_code,recipient,notes,longitude,latitude,revision','postmark_replacements'=>'original_id,replacement_id'],
        'atlas.sql'=>['postmark_destinations'=>'letter_id,scope,country','postmark_atlas'=>'id,owner_id,revision,visibility,scope,country,province,city,district,office_kind,office_name,address,postal_code,stamp_name,stamp_no,stamp_kind,device,upper_ring,lower_ring,longitude,latitude,photo,thumbnail,updated_at','postmark_atlas_policy'=>'id,guest_open','postmark_atlas_reviews'=>'id,stamp_id,revision,actor,review_source,decision,created_at','postmark_atlas_shared'=>'id,owner_id,revision,visibility,scope,country,province,city,district,office_kind,office_name,address,postal_code,stamp_name,stamp_no,stamp_kind,device,upper_ring,lower_ring,longitude,latitude,photo,thumbnail,updated_at'],
        'atlas-review-notes.sql'=>['postmark_atlas_review_notes'=>'review_id,reason_code'],
    ];
}

function postmark_extra_columns(): array {
    return [
        'postmark_letters.return_carrier'=>"VARCHAR(20) NOT NULL DEFAULT 'china-post'",
        'postmark_letters.mail_language'=>"VARCHAR(2) NOT NULL DEFAULT 'zh'",
        'postmark_pool_members.mail_language'=>"VARCHAR(2) NOT NULL DEFAULT 'zh'",
        'postmark_pool_notices.mail_language'=>"VARCHAR(2) NOT NULL DEFAULT 'zh'",
        'postmark_dispatch_batches.carrier'=>"VARCHAR(20) NOT NULL DEFAULT 'china-post'",
        'postmark_tracking_cache.last_error'=>"VARCHAR(32) NOT NULL DEFAULT ''",
    ];
}

function qsl_platform_columns(): array {
    return [
        'display_name'=>['qsl_platform_users',"VARCHAR(32) NOT NULL DEFAULT ''"],
        'ban_until'=>['qsl_platform_users','DATETIME NULL'],
        'permissions'=>['qsl_platform_users','TEXT NULL'],
        'code_cipher'=>['qsl_platform_invites','TEXT NULL'],
        'banned'=>['qsl_platform_invites','TINYINT NOT NULL DEFAULT 0'],
        'deleted'=>['qsl_platform_invites','TINYINT NOT NULL DEFAULT 0'],
        'invites_enabled'=>['qsl_platform_settings','TINYINT NOT NULL DEFAULT 1'],
        'site_url'=>['qsl_platform_settings',"VARCHAR(255) NOT NULL DEFAULT 'http://127.0.0.1:8090'"],
        'invite_days'=>['qsl_platform_settings','INT NOT NULL DEFAULT 7'],
    ];
}

function qsl_schema_pending(PDO $pdo): array
{
    $columns = [];
    $prefix = $pdo instanceof MemberPDO ? $pdo->prefix() : '';
    $tables = ['qsl_cards','table_hrd_contacts_v01','station_profile'];
    foreach(qsl_schema_manifest() as $group)array_push($tables,...array_keys($group));
    $physical = array_map(static fn(string $name): string => $prefix.$name,$tables);
    $slots = implode(',',array_fill(0,count($physical),'?'));
    $rows = $pdo->prepare("SELECT TABLE_NAME,COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ($slots)");
    $rows->execute($physical);
    foreach ($rows->fetchAll(PDO::FETCH_NUM) as [$table, $column]) {
        $columns[strtolower(substr($table,strlen($prefix)))][strtolower($column)] = true;
    }
    if (isset($columns['qsl_cards']) || isset($columns['table_hrd_contacts_v01']) || isset($columns['station_profile'])) {
        throw new QslSchemaException('检测到其他业务系统数据，请使用独立的求戳信数据库。');
    }
    $pending = [];
    foreach (qsl_schema_manifest() as $file => $tables) {
        foreach ($tables as $table => $required) {
            if (!isset($columns[$table])) { $pending[$file] = true; continue; }
            foreach (explode(',', $required) as $column) {
                if (isset($columns[$table][$column])) continue;
                if (isset(postmark_extra_columns()[$table.'.'.$column])) { $pending[$table.'.'.$column]=true; }
                elseif ($table === 'admin_sessions' && $column === 'idle_timeout') {
                    $pending['session-idle-timeout'] = true;
                } elseif($table==='postmark_letters'&&in_array($column,['record_kind','postcard_subject','outbound_carrier'],true)) {
                    $pending['postmark-column-'.$column]=true;
                } elseif ($table==='postmark_mail_templates' && $column==='record_kind') {
                    $pending['postmark-mail-kinds']=true;
                } elseif (isset(qsl_platform_columns()[$column]) && qsl_platform_columns()[$column][0] === $table) {
                    $pending['platform-column-' . $column] = true;
                } else {
                    throw new QslSchemaException('本站已有数据表结构不兼容，自动初始化已停止；请联系管理员检查结构，已有数据不会被删除。');
                }
            }
        }
    }
    return array_keys($pending);
}

function ensure_qsl_schema(PDO $pdo, string $root): void
{
    $locked = false;
    $lockName = '';
    try {
        if (!qsl_schema_pending($pdo)) return;
        if ($pdo->inTransaction()) throw new QslSchemaException('数据库初始化必须在业务事务开始前完成，请重试。');
        $name = (string) $pdo->query('SELECT DATABASE()')->fetchColumn();
        if ($name === '') throw new QslSchemaException('请先配置本站数据库名称。');
        $lockName = 'qsl-schema-' . substr(hash('sha256', $name), 0, 48);
        $lock = $pdo->prepare('SELECT GET_LOCK(?, 10)'); $lock->execute([$lockName]);
        if ((int) $lock->fetchColumn() !== 1) throw new QslSchemaException('数据库正在初始化，请稍后重试。');
        $locked = true;
        // Recheck after locking: another request may already have applied the migrations.
        foreach (qsl_schema_pending($pdo) as $file) {
            if (isset(postmark_extra_columns()[$file])) {
                [$table,$column]=explode('.',$file); $pdo->exec('ALTER TABLE '.$table.' ADD COLUMN '.$column.' '.postmark_extra_columns()[$file]); continue;
            }
            if ($file === 'session-idle-timeout') {
                $pdo->exec('ALTER TABLE admin_sessions ADD COLUMN idle_timeout TINYINT NOT NULL DEFAULT 0');
                continue;
            }
            if ($file==='postmark-mail-kinds') {
                // One ALTER preserves existing templates as postmark templates, including their language.
                $pdo->exec("ALTER TABLE postmark_mail_templates ADD COLUMN record_kind VARCHAR(16) NOT NULL DEFAULT 'postmark', DROP PRIMARY KEY, ADD PRIMARY KEY(record_kind,language)");
                continue;
            }
            if(str_starts_with($file,'postmark-column-')){$column=substr($file,16);$definitions=['outbound_carrier'=>"VARCHAR(20) NOT NULL DEFAULT 'china-post'",'record_kind'=>"VARCHAR(16) NOT NULL DEFAULT 'postmark'",'postcard_subject'=>"VARCHAR(255) NOT NULL DEFAULT ''"];if(!isset($definitions[$column]))throw new QslSchemaException('Unknown postmark field');$pdo->exec('ALTER TABLE postmark_letters ADD COLUMN '.$column.' '.$definitions[$column]);continue;}
            if (strpos($file, 'platform-column-') === 0) {
                $column=substr($file,16); [$table,$definition]=qsl_platform_columns()[$column];
                $pdo->exec('ALTER TABLE `'.$table.'` ADD COLUMN `'.$column.'` '.$definition);
                continue;
            }
            $path = $root . '/database/' . $file;
            $sql = is_readable($path) ? file_get_contents($path) : false;
            if ($sql === false || trim($sql) === '') throw new QslSchemaException('自动初始化缺少 SQL 文件，请完整上传 database 目录后重试。');
            $pdo->exec($sql);
        }
        if (qsl_schema_pending($pdo)) throw new QslSchemaException('数据库初始化尚未完成，请检查 SQL 文件后重试。');
    } catch (PDOException $error) {
        error_log('QSL schema initialization failed: SQLSTATE ' . $error->getCode());
        throw new QslSchemaException('数据库自动初始化失败，请检查本站数据库 CREATE / ALTER 权限及连接；修复后重试，已有数据不会被清空。', 0, $error);
    } finally {
        if ($locked) {
            try { $stmt = $pdo->prepare('SELECT RELEASE_LOCK(?)'); $stmt->execute([$lockName]); }
            catch (PDOException $error) { error_log('QSL schema lock release failed'); }
        }
    }
}
