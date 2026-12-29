# 邮迹 MySQL 与 SQLite 备份、校验和比对

## 整站加密归档与空库恢复

`V.0.1.87.beta` 沿用现有归档格式。`postmark_journal` 包含交寄计划、费用、个人收藏和定期检索策略。恢复到隔离环境时先阻止外部网络访问，检查站点策略和服务商配置，避免测试副本重复调用。

从 2.0.0-beta.83 起，主程序 `postmark` 提供独立命令行工具。图形界面的数据库迁移和下面的归档操作可以分别使用。旧的 `postmark-migrate` 仍保留。新归档只用于相同发行版和应用版本，不能直接读取历史 PHP 备份。升级前请保留本版完整程序和说明。

### 创建及离线核验

使用有权限的服务账号，先暂停其他写入。归档源沿用当前受管数据库设置或服务器环境变量。确保站点专属配置目录、用户名、安装版本和名录路径指向正确实例。先在隔离副本演练。下面的路径均为示例，请换成独立的绝对路径。

```sh
./postmark -archive keygen -archive-key /secure-offline/postmark.key
./postmark -archive backup -archive-key /secure-offline/postmark.key \
  -archive-file /secure-backups/postmark-01.age
./postmark -archive verify -archive-key /secure-offline/postmark.key \
  -archive-file /secure-backups/postmark-01.age
```

- `keygen` 独占创建 32 字节随机密钥的 Base64 文件。密钥和归档分开离线保管。Unix 密钥文件应仅本人可读写，Windows 另配置私有目录权限。密钥丢失后不能再读档。不要把任何备份放到网页目录、仓库、安装包或公开共享盘。
- `backup` 用 [age](https://pkg.go.dev/filippo.io/age) 流式加密本版支持的业务及成员表、图片、对话和设置。保留高水位编号。包含安装身份、站点名称、站点主机和已配置的模型主密钥。设置 `POSTMARK_OFFICES_DB` 时同时生成一致的 SQLite 快照，设置 `POSTMARK_GUIDE_REFERENCES` 时封存该线索文件。临时名录快照位于归档的父目录下，应使用受保护的加密存储。
- 可明确指定 `-archive-config /secure-config/site.env` 另行封存一份站点配置文件。归档不自动搜集系统环境、数据库凭据、反代设置、TLS 私钥、程序文件、外部调度或签名密钥。其他运行依赖请另行安全保管。导出的配置只作人工恢复参考，不自动执行。
- `verify` 不连接数据库，检查能否解密、格式、发行版、表定义与摘要、附加文件摘要及归档结束标记。输出路径已存在时不能覆盖。异常退出的文件须单独核实，未通过核验的归档不能用于切换。

### 恢复

创建独立空库。通过受保护的进程环境设置 `POSTMARK_RESTORE_DRIVER`（`mysql`、`mariadb`、`postgresql`）和 `POSTMARK_RESTORE_DSN`。恢复不会自动使用原站业务连接串。MySQL 系列需要与本版配套的 `database` 目录或显式指定 `POSTMARK_SCHEMA_DIR`。

```sh
./postmark -archive restore -archive-key /secure-offline/postmark.key \
  -archive-file /secure-backups/postmark-01.age \
  -confirm-database postmark_verify -restore-dir /secure-restore/rehearsal-01
```

恢复先完整读档，核对实际目标库名，拒绝非空目标。新资料目录必须不存在。导入后逐表核对内容摘要，恢复自增编号，并清理会话、待发送找回邮件、重置令牌和邮箱验证挑战。成功时目录内有 `RESTORED` 和 `recovery-settings.json`，有对应资料时还会出现 `offices.sqlite`、`references.json` 和 `site.env`。这些文件已经解密，须限制访问。

发生错误时不要把部分生成的目录或数据库用于运行。MySQL/MariaDB 可能留下已提交的表。请核对错误并使用新的空库和新目录重试。工具不切换运行中的站点。先在隔离环境核对登录、成员权限、图片、明细、分摊、图鉴及密文可读性。确认恢复目标不会把新请求发回原库或触发外部投递，再安排正式切换。

## 原有的备份与核对工具

需要在 MySQL、MariaDB 与 PostgreSQL 之间复制并切换业务库时，使用[后台数据库迁移](../DATABASE.md)。本文的命令行工具不连接 PostgreSQL。

本工具服务于已部署的求戳信系统，负责只读预检、独立备份、文件校验和恢复后的比对。它不会恢复 MySQL、切换站点、发送邮件，也不会上传文件。

## 迁移范围

- 平台主库包含管理员账号、用户和权限、平台设置、共享图鉴、寄信与合寄记录。表名中的 `qsl_` 和 `admin_` 是现有求戳信系统沿用的命名。
- 同库成员使用 `member_<账号编号>` 标记，实际表前缀为 `u_<Base32 编码>_`。独立成员库名称为 `postmark_u_<账号编号>`。预检从平台成员清单确认二者归属，检查各自关键表，备份时只选择平台库和匹配的独立成员库。
- 仅用于求戳信专用库。预检会拒绝未知表名前缀、缺失的关键表、视图和非 InnoDB 表。它不检查自定义存储过程、事件、数据库账号或授权。使用自定义扩展的站点请另行盘点。
- SQLite 名录可独立处理。可用随附名录初始化，也可对已有网点目录做只读快照。
- 站点程序、独立文件存储、部署配置和系统凭据均不在此工具的复制范围。请另行保留旧站完整运行环境，以便回切。

## 先做本地演练

在 `next/server` 中执行以下命令，复用该目录的 Go 依赖版本。不需要额外的 `go.mod`。示例使用 Go 1.27。

```powershell
go test -count=1 -v ../ops/migrate.go ../ops/migrate_test.go
go test -count=1 -run '^TestStamp' .
go build -o "$env:TEMP\postmark-migrate.exe" ../ops/migrate.go
```

首条命令只使用自动清理的临时 SQLite、合成数据和模拟 MySQL 客户端。覆盖 WAL 快照、新建目录保护、损坏备份、缺少成员表和恢复后行数变化等情况。第二条命令验证图鉴权限、名录导入、修订、恢复、检索和地图，均不需要真实密钥。正式执行备份时需准备与目标部署兼容的 MySQL 客户端 `mysql` 和 `mysqldump`，确认客户端支持工具中的参数。

## 凭据和存放位置

1. 源端单独准备可读平台库和匹配成员库的备份账号。仅在受控主机中使用专用的客户端选项文件，凭据留在本机。工具向客户端传递的是文件路径。不要把密码放进命令行、报告、聊天、截图或代码仓库。
2. Linux 的选项文件权限设为仅所有者可读写。Windows 使用受限 ACL。工具不读取旧站的 PHP 配置、不自动寻找备份账号，也不会沿用进程中的数据库密码变量。旧凭据不出库，目标实例重新配置独立账号和运行环境。
3. 备份目录应位于加密存储，避开工作区、静态站点、同步盘和公开目录。工具只新建目录，不覆盖已有路径。Windows 文件权限继承父目录 ACL，先核对父目录权限。
4. SQL 备份包含业务信息、认证哈希和会话等敏感数据，按生产库同级保护。不得将备份包、名录快照、校验清单、凭据或个人目录打入公开安装包。清单记录的是汇总和摘要，不能防止备份和清单被人同时替换。独立留存可信的清单摘要。
5. 源端预检和备份使用只读连接。恢复时使用专门指向空白隔离实例的选项文件，先确认目标主机和库名。原站与新站绝不同时写入同一份业务数据。

## 预检与备份

下列路径和主库名均为示例。命令按需指定 `-catalog` 或同时指定 `-mysql-options` 与 `-database`。可分开生成两份独立备份，也可以一次同时备份两种数据源。

```powershell
$tool = Join-Path $env:TEMP 'postmark-migrate.exe'
$src = @('-mysql-options','D:\Restricted\source-readonly.cnf','-database','postmark_site','-catalog','D:\Restricted\site-offices.sqlite')
$backup = 'D:\Offline\postmark-migration-001'
& $tool -task preflight @src
```

确认预检结果。名录须有第 11 版或以上的 `catalog` 视图和 `office_fts` 索引。工具检查 `quick_check`、基础表与视图行数、索引对应的行数及修订数量，并对排序后的网点编号、名称、区域、地址、邮编、版本及修订标记计算摘要。MySQL 清单对各表行数逐项计算摘要，避免仅比较总行数。

正式迁移前暂停源站写入和后台任务，等在途事务结束，保留旧服务和旧数据。建议先在隔离环境完整演练恢复，再安排正式切换。

```powershell
& $tool -task backup @src -dir $backup
if ($LASTEXITCODE -ne 0) { throw '备份未完成，请保留现场并另选新目录重试。' }
& $tool -task verify -dir $backup
if ($LASTEXITCODE -ne 0) { throw '校验失败，请勿恢复。' }
Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $backup 'manifest.json')
```

- `backup` 在导出前后分别清点数据，SQLite 使用在线备份接口，覆盖已提交的 WAL 数据。不要直接复制运行中的 SQLite 主文件。
- MySQL 通过单次 `mysqldump` 导出选定库，启用事务快照、二进制十六进制导出和流式读取，禁用覆盖旧表的选项。备份不包含数据库账号、系统授权、定时事件或存储过程。
- 正常完成后目录中包含 `manifest.json` 和对应的 `offices.sqlite`、`postmark.sql`。`verify` 仅在本地核对清单及文件摘要，并重新打开名录验证内容，不连接 MySQL。
- 没有完整清单、命令退出码非零或校验失败的目录不可用于恢复。工具保留现场，不自动删除失败产物。

## 选择名录来源

### 初始化公开名录

1. 使用公开版本随附的 `database/postal-offices.ndjson.gz`。每行由省、市、区县、名称、地址和邮编组成。当前包预期 54,653 行。不要替换为个人名录或带个人修订的导出。
2. 新站指定 `POSTMARK_OFFICES_SEED` 为压缩包的绝对路径，`POSTMARK_OFFICES_DB` 为目标 SQLite 文件的绝对路径。预先建立可写父目录，保存位置须支持同目录硬链接。目标文件须不存在，`POSTMARK_OFFICES_READONLY` 留空。
3. 站长登录独立版，打开「邮局地址簿 → 共享名录 → 初始化名录」。导入只在新文件中创建基础表、修订表和 FTS5 索引。完成全部校验后才启用新文件。若目标已存在，导入会拒绝覆盖。
4. 通过 `-task preflight -catalog <目标文件>` 复核数量和索引，再用地区、网点名及邮编抽查。管理员修订通过独立修订表生效，使用「恢复原始资料」可撤销单个网点的修订。

### 保留已部署的本地名录

1. 用 `-task preflight -catalog <源文件>` 核对兼容性，使用 `-task backup` 创建只读快照。若名录版本过旧，请先在隔离副本中解决兼容问题，不修改原站文件。
2. 运行 `verify` 后，把备份中的 `offices.sqlite` 复制到新站未使用的私有路径，保留原备份。目标服务账号只需要读取权限。
3. 指定 `POSTMARK_OFFICES_DB` 指向副本，设置 `POSTMARK_OFFICES_READONLY=1`。该模式只提供本机检索，禁止导入、修订和恢复，也不会用这个副本的门牌执行地图补查。
4. 运行下一节的 `compare`，校验副本和备份摘要相同。此快照只能保存在私人环境。图鉴的公开或访客开关不会授权上传个人名录。

## 在隔离目标恢复

新实例应当为空且不对外服务，禁止连接旧站发信、物流和模型服务。先确认新实例的地址、身份、字符集和备份清单。SQL 中包含 `CREATE DATABASE` 和 `USE`，目标必须使用相同的库名，不能通过指定默认库改写导入范围。

以下 Windows 示例使用客户端自身读取 SQL，保留原始编码和二进制数据。仅当备份包含 MySQL 时才执行。将示例路径替换为目标实例专用路径。

```powershell
$mysql = (Get-Command mysql.exe).Source
$restore = Start-Process -FilePath $mysql -WindowStyle Hidden -Wait -PassThru -ArgumentList @('--defaults-file=D:\Restricted\target-restore.cnf','--binary-mode=1','--default-character-set=utf8mb4') -RedirectStandardInput (Join-Path $backup 'postmark.sql')
if ($restore.ExitCode -ne 0) { throw '隔离恢复失败，不可切换流量。' }
```

恢复后，在任何登录、会话刷新和业务写入之前，使用目标只读账号对照清单。只备份一种数据源时，比较时也只指定该数据源。

```powershell
$dst = @('-mysql-options','D:\Restricted\target-readonly.cnf','-database','postmark_site','-catalog','D:\NewSite\private\offices.sqlite')
& $tool -task compare @dst -dir $backup
if ($LASTEXITCODE -ne 0) { throw '恢复核对不一致，请勿切换。' }
```

`compare` 核对 MySQL 数据库范围、表名及精确行数摘要，并验证 SQLite 可见网点字段摘要。相同行数不保证每个 MySQL 字段一致，正式切换前还应抽检图片、信件明细、合寄分配和图鉴审核状态。

## 切换与回滚

1. 在新环境单独配置 `POSTMARK_MYSQL_DSN`、`POSTMARK_ROOT_USERNAME`、`POSTMARK_ROOT_VERSION` 和 `POSTMARK_SCHEMA_DIR`。保留原站安装版本标识，目标数据库使用新的专用账号。不得复制旧站配置目录或把凭据嵌入前端。
2. 清单比对通过后，在隔离目标按站点运维流程使旧会话、未使用的重置链接和验证码失效。复核站长和普通成员权限、成员数据隔离、草稿确认、重复提交、图鉴待审隐藏、名录检索以及访客开关。测试副作用只使用合成记录，不发送真实邮件。
3. 首次切换保持旧站停写，确认新服务和反向代理只访问目标数据。优先做只读验收再开放写入。记录切换时间、服务版本和备份清单摘要。
4. 如尚未在新站产生写入，停止新服务，将流量切回保留的旧站，核对连通性和记录后再恢复原后台任务。
5. 如新站已有新增记录，先停写并为新站另建备份。逐项核对新增单号、修订和回收记录，协调增量回迁后再切回。不要直接把旧快照覆盖到已有新数据的实例。
6. 若恢复本身失败，保留日志与失败目录，准备新的空白隔离实例后重新恢复。严禁对旧生产库执行恢复命令。
