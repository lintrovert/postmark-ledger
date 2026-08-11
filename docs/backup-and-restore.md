# 多账号备份与恢复

密码找回补充：备份包括 `qsl_password_resets`、`qsl_recovery_mail` 和 `qsl_recovery_limits`。恢复保留限流计数，但清空全部重置码及待发恢复邮件，避免恢复旧归档后重发可用凭据。发信任务与备份共用维护锁。

2026-11-12：新增邮箱验证表随账号库备份，恢复保留已验证邮箱摘要、时间和发送限流，但清空全部待用验证码及其有效期，避免旧验证码重新生效。备份/恢复仍要求同一版本的兼容表结构；保留旧版程序以恢复旧版归档，再升级，不能直接假设不同版本归档兼容。

## 范围

服务器命令行入口为 `backend/cli/backup.php`，不提供网页下载整站凭据的按钮；通过 HTTP 访问该脚本返回 404。这是服务器运维能力，不授予平台网页管理员读取成员凭据的能力。

备份包括：

- 平台数据库和 `qsl_platform_users` 登记的全部独立账号业务数据库，包括已封禁、已删除但保留的数据库。
- 求戳信、明信片、图片、逐件编码、实寄／套寄、分配、参与人邮箱身份及认领、共享投影、缺失状态、状态登记与撤销历史、跨信件寄回总包、留言和通知快照。
- 通用账号、邮件模板、回邮地址、页脚、审计、邀请码和安全资料。
- 加密的本站配置、成员配置，以及必要的运行密钥、邀请码密钥和固定公钥。
- `backend/config.php`、`backend/install.lock`、`frontend/config.js`。
- `backend/tenant-config/` 内受支持的 PHP 配置文件：文件名由字母、数字、下划线或短横线构成；另包含固定命名的密钥文件。符号链接不支持。

不包括程序源代码、Web 服务器配置、其他应用数据库、外部路径下的配置／CA 证书和离线私钥。程序发布包须另行保留，包括 public/ 入口及路由配置。当前创建和恢复仅允许本地数据库，不操作旧云端，也不发送邮件。

备份要求已完成当前版本自动建表，不在备份中偷偷升级旧库；存在开通未完成账号、未知自定义表、视图或非 InnoDB 表时停止。自定义列/结构不保证恢复兼容。恢复时必须使用与备份 SQL 结构指纹一致的程序版本，再按正常升级流程升级。

## 加密与密钥

整个备份文件使用 PHP Sodium Secretstream XChaCha20-Poly1305 认证加密，独立备份密码通过 Argon2id 派生密钥（3 次计算、64 MiB 内存、随机盐）。按记录流式处理，不将整个数据库或明文 SQL 文件落盘；单条记录上限 64 MiB，配置文件上限 4 MiB。图片以二进制无损编码进入密文。

完整性校验包括最终结束标记、记录顺序、数据库/表清单、计数、配置内容哈希及绑定公钥。可发现错误密码、篡改、截断、尾随数据、非法路径；同时核验归档中的运行密钥能解开全部受支持的配置密文、邀请码密钥能打开邀请码。配置 PHP 仅按系统生成的包装格式解析，不执行归档中的 PHP；缺失／不匹配密钥或插入额外语句会被拒绝。

备份密码不同于账号密码和用户持有的离线 RSA 私钥。`keygen` 创建 32 字节随机密码的十六进制表示，不打印密码，不覆盖已有文件。密码文件必须在网站根目录之外，妥善保存到独立离线位置；不要与唯一一份备份共同存放。丢失备份密码无法解开整站备份，离线 RSA 私钥也不能替代该密码。备份文件包含恢复密钥，泄漏“备份 + 密码”相当于泄漏整站数据。

Linux 尝试对密码/密文及私有配置设置 0600，恢复公钥和运行密钥设置 0400；Windows 应额外通过 NTFS ACL 限制读取者。加密不能替代本机访问控制或数据库 TLS。只恢复自己生成、来源可信的备份，私有 PHP 配置会在部署后执行。

接口参考：[PHP Secretstream](https://www.php.net/manual/en/function.sodium-crypto-secretstream-xchacha20poly1305-init-push.php)、[PHP Argon2 密钥派生](https://www.php.net/manual/en/function.sodium-crypto-pwhash.php)。

## 环境

- PHP CLI 8.2 或兼容版本，PDO MySQL、OpenSSL、Sodium；建议 `memory_limit=256M` 或更高。
- 本机运行建议始终加载 GD、Sodium 和 OpenSSL 配置；维护工具必须启用 Sodium。
- 不需要 mysqldump、mysql 客户端、Node.js 或 Composer。
- 备份连接需读取平台及其账号库；恢复连接需建库、建表、插入、修改结构、清空会话，以及失败清理所需的删库权限。当前仅接受 127.0.0.1、localhost 或 ::1，远端参数会在连接前拒绝。
- 输出文件的父目录必须事先存在，且不在网站根目录内；恢复配置目录必须不存在，其父目录已存在。

## 创建与校验

以下在项目根目录执行，示例私密目录 `/srv/postmark-private` 和备份目录 `/srv/postmark-backups` 需预先建立并限制访问：

```sh
php backend/cli/backup.php keygen --password-file=/srv/postmark-private/backup-password.txt
php -d memory_limit=256M backend/cli/backup.php create --file=/srv/postmark-backups/site.qslbackup --password-file=/srv/postmark-private/backup-password.txt
php -d memory_limit=256M backend/cli/backup.php verify --file=/srv/postmark-backups/site.qslbackup --password-file=/srv/postmark-private/backup-password.txt
```

本机 Windows PowerShell 的等价入口：

```powershell
& 'D:\xampp\php\php.exe' -d extension=php_sodium.dll -d memory_limit=256M backend/cli/backup.php help
```

将 `help` 换为上述子命令，路径改成真实的站外私密目录。工具输出数量/路径或不含密码的错误码；不会把备份密码放入命令参数、日志或网页。`create` 完成后自动再读取完整密文验证一次；`verify` 独立运行，不依赖当前安装的运行密钥，也不连接数据库。

## 恢复流程

1. 在隔离或已停止服务的目标 MySQL 实例上恢复。备份中的平台库名及全部账号库名必须都不存在，连空库也会拒绝；不提供覆盖或自动删旧库选项。
2. 使用相同程序版本和绑定公钥运行工具。先执行 `verify`。
3. 在站外私密文件中配置目标 MySQL 连接。文件为 JSON，不是 PHP，内容示例如下。
4. 执行带 `--apply` 的恢复命令。工具再次完整校验后创建库，将归档中的配置文件原样恢复到独立新目录，配置本身仍为加密信封，不改当前网站配置。
5. 检查恢复数量、抽查图片、账号及凭据。所有 `admin_sessions` 已清空，用户须重新登录。
6. 在目标网站部署对应程序发布包和恢复的配置目录。若数据库主机/账号/密码发生变化，通过现有解密／加密写入函数更新恢复配置的 `db` 段，禁止改成明文；恢复工具不会自动改用目标连接账号。前后端 URL、CORS、邮件、外部 CA 路径也应核对后再开放服务，避免测试环境发送真实邮件。

源库和目标库应使用兼容的数据库版本、字段类型及排序规则。恢复测试使用 MariaDB 10.4.32，跨版本恢复需要单独验证。字段顺序不同不影响恢复，字段定义或排序规则不兼容时拒绝写入。旧版静态 `admin_token` 属于配置，不会被清空会话表撤销，需要运维自行轮换。

目标连接 JSON 示例（示例值，不是真实凭据）：

```json
{
  "host": "127.0.0.1",
  "port": 3306,
  "username": "postmark_restore",
  "password": ""
}
```

可选 `ssl_ca` 指向可信 CA 文件，开启证书校验；不要将此 JSON 放进网站目录。数据库名称从备份清单读取，不支持借恢复重命名或合并账号库。

```sh
php -d memory_limit=256M backend/cli/backup.php restore --file=/srv/postmark-backups/site.qslbackup --password-file=/srv/postmark-private/backup-password.txt --target-config=/srv/postmark-private/restore-target.json --files-dir=/srv/postmark-recovered --apply
```

恢复使用程序自带 SQL 创建表，仅通过参数化 INSERT 写数据，不执行备份提供的 CREATE/DROP SQL。外键保持开启，核对字段、行数及自增序列；数据恢复失败则回滚，并仅尝试删除本次创建的新数据库/文件。MySQL DDL 不能完整事务回滚，网络中断或权限变化可能阻碍清理；`RESTORE_FAILED_CLEANUP_REQUIRED` 表示需人工检查目标，不能当作已成功恢复。

## 一致性和维护锁

备份/恢复对当前项目取得排他维护锁；本站 PHP API 和安装过程使用共享锁。现有请求未结束时维护命令返回 `QSL_MAINTENANCE_BUSY`，可稍后重试。维护期间 API 返回 503 和 `Retry-After: 30`，静态页面仍可打开，命令退出后自动恢复。

锁文件为 `backend/.operations-lock.php`；首次创建需目录可写，网站随后需可读此文件，维护进程需可读写。不要删除正在使用的锁文件来解除维护，否则会破坏互斥。

数据库采用同一连接、跨库 InnoDB 一致性快照；表结构在备份中不修改。手工 SQL、第三方脚本、另一份部署或其他服务器节点不受此文件锁保护，因此生产备份窗口应暂停所有这些写入者，尤其是建表/改表任务。恢复目标必须保持离线。当前方案不是跨主机全局维护锁，也不是持续增量备份。

public/ 是唯一站点公开目录，frontend/ 保存页面与资源源文件，backend/、database/ 和密钥位于公开目录之外。所有请求通过 public/index.php；对外路径使用 /letters、/api/letters、/parcel 和 /return-parcel。

## 常见错误

| 错误码 | 处理 |
| --- | --- |
| BACKUP_LOCAL_DATABASE_REQUIRED | 当前仅允许本机数据库，不要填写旧云端地址 |
| BACKUP_RUNTIME_KEY_MISSING / VAULT_AUTHENTICATION_FAILED | 归档缺失密钥或配置无法解密，从完整备份恢复；不要重置运行密钥 |
| BACKUP_CONFIG_FORMAT_INVALID | 配置不是当前系统生成的加密包装格式，核对版本和文件来源 |
| BACKUP_SODIUM_REQUIRED | 为 PHP CLI 启用 Sodium 扩展 |
| BACKUP_PASSWORD_OR_INTEGRITY_FAILED | 检查密码和文件来源；不要尝试覆盖现有数据 |
| BACKUP_TRUNCATED / BACKUP_INCOMPLETE | 重新取得完整备份 |
| BACKUP_SCHEMA_VERSION_MISMATCH | 使用匹配的程序发布版本校验/恢复 |
| BACKUP_SCHEMA_UPGRADE_REQUIRED | 先完成本站正常自动迁移，再重新备份 |
| BACKUP_ACCOUNT_PROVISIONING_OR_INVALID | 完成或处理账号开通状态后重试 |
| BACKUP_CUSTOM_TABLES_UNSUPPORTED | 核对是否混入其他应用或自定义表，不要随意删表 |
| QSL_MAINTENANCE_BUSY | 等待当前请求或其他维护任务结束 |
| RESTORE_DATABASE_EXISTS | 改用无同名数据库的隔离目标；工具不会覆盖 |
| BACKUP_DESTINATION_EXISTS | 使用新的文件名或配置恢复目录 |
| RESTORE_ARCHIVE_CHANGED | 恢复期间文件发生变化，固定文件来源后重试 |
| RESTORE_FAILED_CLEANUP_REQUIRED | 人工核查本次新建库/文件的残留，确认后再重试 |

## 验收

`tests/backup-smoke.php` 使用三个临时库，涵盖已启用、待审核、已删除账号、多 MiB 二进制图片、UTF-8 文本、原始配置密文、独立密码、丢失当前运行密钥后的备份校验、密钥生成及 CLI 创建/校验/恢复、HTTP 拒绝、维护互斥、已有目标拒绝、外键失败清理、自增序列和会话失效。还覆盖错误密码、篡改、截断、越界路径和错误恢复密钥。2026-11-17 共 155 项通过。新增逐表数据一致性检查覆盖所有 postmark 表，以及恢复后的缺失／实寄统计、已打印编码锁、跨信件总包二维码和公开信息隐私；失败路径覆盖图片及装包外键错误后的新库／暂存目录清理。不会改动正式业务库。

此演练使用随机命名的临时本机数据库，没有为当前正式本地数据生成离线备份。真实断电、进程强制终止、磁盘故障及任意数据库跨版本恢复仍未验证。

## 地址簿与跨版本恢复
