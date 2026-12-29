# 邮迹社区版服务端

使用 Go 1.27 和 Gin 提供接口。业务数据库支持 MySQL、MariaDB 与 PostgreSQL，名录使用 SQLite FTS5。服务默认只监听本机回环地址。前端位于 [../web](../web)，通过同源的 `/api/` 访问。旧版 PHP 源码见仓库的 legacy/php 分支。

当前版本为 `V.0.1.87.beta`，发行版标识为 `community`。可[下载本版程序和校验文件](https://github.com/lintrovert/postmark-ledger/releases/tag/V.0.1.87.beta)，也可在下面的源码目录构建。

## 本机演示

在 `next/server` 中执行以下 PowerShell 命令。需要已安装 Go、Node.js 和 npm。

```powershell
Push-Location ../web
npm ci
npm run build
Pop-Location
go run . -demo -web ../web/dist
```

打开 [本机工作空间](http://127.0.0.1:8091/)。登录页可填入两组演示账号。

| 角色 | 用户名 | 密码 | 可体验内容 |
| --- | --- | --- | --- |
| 成员 | `demo` | `Demo1234!` | 建单、合寄、核收、个人设置。合成邮箱已验证 |
| 站点管理员 | `admin` | `Local1234!` | 独立信件空间、审批账号、管理成员权限、配置模型和站点 |

演示使用内存库、合成名录和模拟模型。账号、密码和业务修改在进程退出后清空。重置链接与邮箱验证均在本机模拟，邮件测试和业务通知也不会连接 SMTP。请勿填写真实资料或密钥。旧版 MySQL 中名为 `demo` 的公开账号仍受只读限制。

可在两个终端分别执行 `go run . -demo` 和前端目录的 `npm run dev` 进行联调。可用 `-addr 127.0.0.1:8092` 更换端口，此时需同步调整前端开发代理。未传 `-web` 时仅提供接口，传入后开放入口页面、主屏幕资源和 `assets/` 中允许的静态文件。未知 API 返回 JSON 404。

## 从留言到建单

1. 登录成员账号，提交合成留言 “帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，收到后和之前的东西一起寄回来”。
2. 核对地区、候选网点、物品和寄回要求。输入 “风景戳再加两张”，检查明细和合计是否符合预期。重名、数量不符、邮局或收件地址待核实时，先补充或手工修改。
3. 选定网点并确认草稿。助手只生成预览，最终写入由普通建单接口完成。重试时应沿用原草稿编号，不要重新生成编号。
4. 测试账号隔离时，可使用另一个浏览器配置文件登录站点管理员，分别检查信件、个人地址和通知模板。管理员可以在用户管理中关闭成员的录入或地址权限，后端会在下次请求重新校验。

## 全新安装

推荐先阅读[数据库说明](../DATABASE.md)，使用 `-setup` 本机向导。以下步骤适用于通过环境变量初始化的站点。

仅在显式指定的 MySQL、MariaDB 或 PostgreSQL 空库中使用 `go run . -init`。请先由数据库管理员创建专用空库，使用能查看该库全部对象并具备建表权限的账号。数据库名不得是系统库或成员独立库。安装与演示互斥，安装完成后程序退出，不启动 Web 服务。

1. 设置 `POSTMARK_DB_DRIVER` 和对应连接参数，再配置 `POSTMARK_ROOT_USERNAME` 与 `POSTMARK_ROOT_VERSION`。MySQL 系列从源码启动时还需 `POSTMARK_SCHEMA_DIR`。安装版本为随机 32 字节编码成的 64 个小写十六进制字符。请保存该值，后续启动沿用。可指定 `POSTMARK_ROOT_EMAIL`，初始邮箱仍须验证。
2. 单独注入一次性环境变量 `POSTMARK_ROOT_PASSWORD`。至少 8 个字符，包含大写字母、小写字母、数字、符号中的两类，最多 72 字节。不要在启动参数或命令历史中填写密码。
3. 执行 `go run . -init`。安装会检查空库，按数据库类型建立表和索引并写入管理员密码散列。PostgreSQL 使用程序内嵌的表定义。公开注册和邀请默认关闭。安装不会清理既有对象。若 MySQL 在 DDL 期间失败，可能留下部分表，需要先核查原因并改用新的空库。
4. 清除 `POSTMARK_ROOT_PASSWORD`，保留平台库连接、登录名和安装版本。使用 `go run . -web ../web/dist` 启动，配置站点地址并核对个人设置。

## 连接已有业务库

如果已通过向导安装或在后台迁移，沿用服务账号和持久配置目录即可。没有加密配置的站点沿用以下环境变量。建议先在隔离的测试库验证。此模式会写入所配置的数据库，包括登录会话、安全事件和业务记录。不要将测试指向日常使用的库。普通启动不会读取 PHP 配置或创建平台管理员。

| 环境变量 | 用途 |
| --- | --- |
| `POSTMARK_DB_DRIVER` | `mysql`（默认）、`mariadb` 或 `postgresql` |
| `POSTMARK_POSTGRES_DSN` | PostgreSQL 连接 URI，需指定用户名、主机和独立业务库。未显式指定 TLS 模式时使用 `verify-full` |
| `POSTMARK_DB_DIR` | 业务连接配置目录，须由服务账号持有，详见[连接配置与密钥](../DATABASE.md) |
| `POSTMARK_MYSQL_DSN` | go-sql-driver/mysql 连接串，所选数据库须为求戳信平台库。示例为 `test_user:example@tcp(127.0.0.1:3306)/postmark_test?charset=utf8mb4` |
| `POSTMARK_SITE_NAME` | 可选的显示名称。默认使用「邮迹」，最长 24 字。 |
| `POSTMARK_ROOT_USERNAME` | 平台管理员登录名 |
| `POSTMARK_ROOT_VERSION` | 已有平台管理员的 `qsl_admin_accounts.install_version`。启动会检查对应记录 |
| `POSTMARK_SCHEMA_DIR` | MySQL 系列安装和开通成员时使用的可信 `database` 目录绝对路径。发行版可自动识别相邻目录 |
| `POSTMARK_OFFICES_DB` | 为独立版准备的邮局目录 SQLite 路径。建议使用目录副本 |
| `POSTMARK_OFFICES_SEED` | 可选的项目邮局名录导入源 |
| `POSTMARK_AMAP_KEY` | 可选的高德 Web 服务密钥，用于地图相关操作 |

已有 MySQL 库可按原版表结构核验。缺少个人偏好表时，先备份并在副本导入 `settings.sql`。PostgreSQL 请使用安装向导、`-init` 或后台迁移建立完整结构。

成员只允许使用 `member_<32位账号ID>` 或 `postmark_u_<32位账号ID>`。前者按原规则生成 Base32 表前缀，后者用于访问原有独立 MySQL 库。后台迁移会将独立成员库转换为同库隔离表。新成员由管理员审批或使用有效邀请码开通，建表完成前禁止登录。注册和邀请策略由站点管理员管理。邀请码只在签发时显示一次。成员权限沿用原有十项开关，管理员身份独立判定。

## 可选的本机 HTTPS 反向代理

默认只接受本机地址。正式站点可设置 `POSTMARK_SITE_HOST=letters.example.invalid`，将示例主机名替换为实际域名。填写单个主机名，不带协议、路径、通配符或默认的 443 端口。已安装的站点还需在站点设置中核对 HTTPS 地址，新安装会使用配置的主机名。

参考 [Nginx 配置示例](nginx.conf.example) 和 [Nginx 代理请求头文档](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_set_header)。反向代理与 Go 进程需在同一主机，后端仍只监听回环地址。代理应覆盖客户端提供的转发头并传入原始主机名、`X-Forwarded-Proto: https` 和单个 `X-Real-IP`。配置非默认 HTTPS 端口时，主机名和代理传给后端的两个 Host 头都要带相同端口。

启用该模式后，直接访问本机后端、错误主机名或跨源表单都会被拒绝。Cookie 启用 Secure。仅在信任同机进程时使用该配置。演示模式不采用反向代理设置，勿将演示服务对外开放。

## 站点地址、主屏幕与内置 SSL

「站点与页脚」保存的站点地址仅接受 HTTP 或 HTTPS 来源，支持带端口的域名、IPv4 及带方括号的 IPv6。不要填入页面路径、用户信息、参数或片段。`/manifest.webmanifest` 使用同源的 `/app-launch` 作为入口。启动时按站点设置跳转到工作台，未配置时使用相对链接。反代需转发这两条路径和 `/assets/` 下的图标。密码重置仅使用可信 HTTPS 地址或本机回环入口，外部 HTTP 地址不会发送重置链接。

### 反向代理

已配置 `POSTMARK_SITE_HOST` 时，由代理终止 HTTPS。本程序仍在回环端口运行，不创建第二套证书或占用 80、443 端口。填入 `https://` 地址只指定对外协议，证书仍在 Nginx、OpenResty 或面板上维护。

### 在独立安装中启用

1. 正式服务未设置 `POSTMARK_SITE_HOST` 时，可以保留回环管理端口并额外启用内置 SSL。建议事先设置 `POSTMARK_TLS_DIR` 为服务账号独占的绝对目录，避免放进静态目录或发行包。默认在该账号的配置目录下，按安装标识隔离。Unix 目录权限为 `0700`，文件权限为 `0600`。Windows 请限制目录 ACL。证书与私钥保存在此目录，文件本身不加密，应按密钥管理并做好独立备份。
2. 先在本机保存站点地址。内置监听默认使用 443，保留显式非标准端口。若来源正是本机的 HTTP 管理端口，会改用 443。请确认监听端口可用、服务具备绑定权限且防火墙允许访问。域名或非回环 IP 会开启对外监听。不要把 HTTP 管理入口转发到公网。
3. 从「启用内置 SSL」选择上传或自动签发。手动上传的 PEM 证书链应将站点证书放在最前，并配上匹配的未加密私钥。上传检查有效期、主机名、密钥对和证书链顺序。设备信任和手动证书更换由管理员负责。
4. 免费自动签发使用 [Let’s Encrypt HTTP-01](https://letsencrypt.org/docs/challenge-types/)，域名需正确解析到本站，或使用公开可路由的 IP。公开 IP 使用[短期证书](https://letsencrypt.org/2026/01/15/6day-and-ip-general-availability/)。申请和续期均需公网可达的 80 端口。首次签发成功后，服务会在证书有效期剩约三分之一时续期，失败保留原证书并重试。可在「管理证书」中手动续期。
5. 签发中临时锁定网址。启用后，网页及服务端都禁止编辑协议、域名、IP 或端口。更换证书不会解锁。关闭内置 SSL 后停止监听与续期，恢复原站点地址并保留已保存证书。从外部 HTTPS 关闭时，本次访问会断开，请使用本机管理入口继续设置。演示版不接收真实私钥。

## 系统更新

参见 [HOTA v1](../HOTA.md)。社区版内置 NPCTeam 更新中心的验签公钥。设置 `POSTMARK_HOTA_DIR` 为发行目录和网页目录之外的独立绝对路径，保存更新偏好、经验证的版本和回退信息。Unix 使用权限 `0700`。若使用单独管理的信任根，可将 `POSTMARK_HOTA_PUBLIC_KEY` 设为网页目录之外的 RSA 发布公钥绝对路径。显式配置无效或未设置更新目录时，主程序正常运行，`POST /api/hota/push` 返回 404。调度和启动检查由应用完成，不需要额外的计划任务。

## 模型与邮件

`POSTMARK_SEARCH_PROVIDER=bailian` 将网页查戳初始来源设为百炼。管理员可在模型页独立选择仅查本地，或指定用于网页检索的百炼模型和相应凭据。已保存的选择优先于环境默认。理解留言与检索相互独立。账号对话历史使用 `POSTMARK_AI_MASTER_KEY`，会自动创建 `postmark_agent_history` 表，必须保留原密钥以读取历史。

以下配置只用于非演示服务。所有密钥放在服务端的环境变量或受管密钥存储中，避免写入源码、浏览器构建产物及命令历史。

- 设置 POSTMARK_AI_ENABLED=1 启用模型。POSTMARK_AI_PROVIDER 支持 bailian（默认）、deepseek、mimo 或 custom。前三者分别使用 POSTMARK_BAILIAN_KEY、POSTMARK_DEEPSEEK_KEY 和 POSTMARK_MIMO_KEY。
- `POSTMARK_AI_MODEL` 选择模型名，`POSTMARK_AI_TIMEOUT` 为超时秒数。自定义兼容服务需在服务端指定 `POSTMARK_AI_URL` 和 `POSTMARK_AI_KEY`。非回环地址需使用 HTTPS。
- 如需从管理页保存配置，提供 `POSTMARK_AI_MASTER_KEY`，值为随机 32 字节的 Base64 编码。首次保存会创建平台表 `postmark_ai_settings`。主密钥需与数据库分开备份。真实模型与外部地图可能消耗额度，先用合成样例测试。
- 默认关闭邮件。启用需同时提供 `POSTMARK_SMTP_ADDR`（如 `smtp.example.invalid:465`）、`POSTMARK_SMTP_USER`、`POSTMARK_SMTP_PASSWORD`、`POSTMARK_SMTP_FROM`。`POSTMARK_SMTP_SECURITY=tls` 使用隐式 TLS，`starttls` 强制在认证前升级连接。使用 PLAIN 认证，校验服务器证书。重置链接使用站点设置中的地址，启用前应确认地址能正确打开独立版。
- 邮箱验证须登录后提交邮件中的验证码，10 分钟内有效。重置链接有效期 15 分钟，成功后撤销原会话。发信测试只允许向本人已验证邮箱发送。明信片与回收通知还需开启个人邮件开关并逐封预览确认。提交结果不确定时先核实是否收到，再决定是否重试。

## 物流查询

站点管理员在物流设置中选择服务商、平信前缀、刷新间隔及参与人刷新权限。独立版使用专属环境变量，不读取或覆盖旧版凭据列。

| 服务 | 所需环境变量 |
| --- | --- |
| [17TRACK](https://plus.17track.net/docs/api-reference/v2.4/gettrackinfo) | `POSTMARK_17TRACK_KEY` |
| [51Tracking](https://www.51tracking.com/v2/api-index.html) | `POSTMARK_51TRACKING_KEY` |
| [快递 100](https://api.kuaidi100.com/document/5f0ffb5ebc8da837cbd8aefc) | `POSTMARK_KUAIDI100_KEY` 与 `POSTMARK_KUAIDI100_CUSTOMER` |

可在本机演示中登录管理员，查看北湖邮政所的模拟寄出及回邮轨迹。GET 只读取缓存。POST 会尝试查询，非演示模式会将承运人代码和单号发给所选服务商，未登记的单号可能会由 17TRACK 或 51Tracking 注册。无需也不会发送姓名、电话和地址。部分运单另需电话校验，可能无法取得轨迹，详见[快递 100 实时查询说明](https://api.kuaidi100.com/document/5f0ffb5ebc8da837cbd8aefc)。

站点管理员可手动刷新。参与人须已验证邮箱、具有对应的合寄记录且站点已允许参与人刷新。一般查询冷却 60 秒，快递 100 为 30 分钟。开启自动查询后，管理员可由外部调度程序对目标记录发送带 `scheduled=1` 的 POST，按配置的 30 至 10080 分钟间隔执行。默认继续使用外部调度。也可在「系统管理 → 物流查询」明确开启「由邮迹定时查询」。内置模式每分钟检查到期任务，按账号和行程轮换，每轮最多发起 12 次。多次查询失败时暂停至下一个间隔。已结束行程、无单号和平信不发起查询。切换前请停掉重复外部任务并核对费用。演示服务没有真实轮询。

## 接口清单

接口统一使用 `/api/` 前缀。JSON 请求需带 `Content-Type: application/json`。成功响应由 `data` 包装，失败返回 `error`，部分错误另有 `code`。浏览器使用 HttpOnly、SameSite=Strict 的 Cookie。普通会话空闲时限 1 小时，仅显式活动续期，记住浏览器时为 30 天。演示与 MySQL 模式使用不同的 Cookie 名称。

| 范围 | 已接入的路径及主要行为 |
| --- | --- |
| 基础 | `GET health`、`GET site`、`GET site?session=1`、`POST auth`。会话操作使用 `auth?action=session|activity|logout` |
| 注册与安全 | `GET/POST register`、`POST password-reset`、`GET/POST email-verification`、`GET account-sessions`、`POST account-security`、`GET security-events` |
| 个人设置 | `GET/PUT account`、`GET/PUT settings`、`GET/PUT letter-mail-settings?kind=postcard|pool_return`、`POST mail-test` |
| 站点管理 | `GET/PUT appearance`、`GET/POST platform`、`GET platform-audit`、`GET/PUT tracking-settings`。成员通过 `GET/POST invites` 管理自己的邀请 |
| 助手与名录 | `POST agent`、`POST agent/map`、`POST agent/guide`、`GET/POST agent/settings`、`POST agent/test`、`POST agent/letter`、`GET/DELETE agent/history`、`GET offices`、`GET/POST office-directory` |
| 信件与合寄 | `letters`、`letter-pool`、`letter-receive`、`unit-receive`、`unit-events`、`unit-delete`、`dispatch`、`my-pool`、`participant-receive` |
| 通知 | `GET letter-mail?id=信件ID` 预览，合寄另加 `member_id`。向相同地址 POST `{"action":"send","confirm":true,"preview_digest":"预览返回值"}`。重复或已变化的预览返回 409 |
| 物流 | `GET/POST letter-tracking?leg=outbound&id=信件ID`，回邮用 `leg=return`，寄回批次用 `leg=batch&batch_no=批号`。参与视图另传 `participant=1&owner=来源账号ID` |
| 打印、扫码与资料 | `letter-units-print`、`return-print`、`letter-print-mark`、`letter-public`、`postmark-public`、`return-public`、`workdesk`、`letter-images`、`stamp-atlas` |

### 集戳与业务辅助接口

| 路径 | 方法 | 作用及权限 |
| --- | --- | --- |
| `/api/agent/search-test` | POST | 仅管理员。确认后使用固定公开词测试百炼网页搜索，返回来源数与耗时。 |
| `/api/agent/import` | POST | 信件和编辑权限。提交公开文字或链接整理线索。主动读网页与模型提取互斥。只允许核准的公开公告及笔记原文地址，限制响应大小、次数并拒绝重定向。 |
| `/api/stamp-book` | GET、POST、DELETE | 信件权限读取本人收藏和提醒。写入需要编辑权限。已有记录必须带版本号。默认匹配已审核图鉴和本人近期的查戳结果。可单独选择定期检索。 |
| `/api/mail-plan?id=…` | GET、PUT | 信件权限读取个人交寄计划。保存或清除需要编辑权限，校验信件与计划版本。 |
| `/api/agenda?month=YYYY-MM&days=30` | GET | 仅本人日历、临期提醒、未回收统计和合寄建议。 |
| `/api/stamp-book/batch` | POST | 信件和编辑权限。一次确认 1 至 40 条个人收藏，整批校验，跳过重复。 |
| `/api/batch-fees?id=…` | GET、PUT | 信件和编辑权限。按批次分摊寄回邮费，金额以分为单位。 |
| `/api/search-schedule` | GET、PUT | 站长查看用量和设置定期检索。修改验证管理员密码，启用还需同意费用。 |
| `/api/receipt-match` | POST | 信件和核收权限。在本人未结清的回信中按地名、邮编、戳名、日期和件数排序，最多返回三条，不含签收令牌，不写入。 |
| `/api/office-stats` | GET | 信件权限。按局名、邮编和地址分组，仅返回本人统计。 |
| `/api/letter-notes?id=…` | GET、PUT | 读取费用和反馈。修改须具备编辑权限并核对信件版本及记录版本。盖戳反馈另需核收权限，金额以分为单位。 |

### 升级说明

- 对外二维码优先采用内置 HTTPS 地址或站点设置的地址。留空跟随浏览器访问来源。扫码只接受本站受信任的地址。更换域名后核对旧标签，尤其是带端口的链接。
- 发信可同时提供纯文本和转义后的 HTML 正文。找回密码链接加入 `qsl_recovery_mail` 加密队列，与重置请求一起写入。优先使用站点已有模型主密钥，否则在受保护的数据库配置目录使用本机密钥。应用重启后每 30 秒处理到期任务。最多提交 4 次，过期、账号变化或撤销时丢弃。SMTP 提交结果不确定时不自动重发。上线时保留原有密钥和配置目录。
- 模型和导入都不会在未核对时直接建单。用户原文、业务字段和打印正文不随界面语言翻译。部分低频提示仍回退中文。完整备份及空库恢复见[离线运维说明](../ops/README.md)。

## 自动测试

```powershell
go test ./...
go vet ./...
go build -o "$env:TEMP\postmark-server.exe" .
```

默认测试使用合成数据、内存库及本机模拟服务。Windows 如具备 MariaDB 测试程序，还可显式设置 `POSTMARK_TEST_MYSQL_HOME` 为包含 `bin/mysql_install_db.exe` 和 `bin/mysqld.exe` 的程序目录，再执行 `go test -count=1 -v ./...`。测试会在临时目录创建独立数据库进程，使用随机本机端口和临时口令，核对进程编号与数据目录后才初始化测试表。不要传业务库连接串。邮件业务测试使用内存模拟投递，不验证真实邮箱送达。

## 按地点查戳

`POST /api/agent/office-stamps` 保留原邮局查询格式。`office` 也可传场馆名称或简称，`region` 过滤同名地点。浏览现场点时允许省略 `office`，传 `location_type` 为 `places`（全部现场点）、`theme_post_office`、`all_non_postal`（所有非邮政点）、`scenic_area`、`museum`、`visitor_center` 或 `non_postal`（其他）。例如 `{"region":"南昌","location_type":"theme_post_office"}`。列表最多返回 60 条，按城市或名称继续筛选。

`POST /api/agent/guide`、查戳对话及按地点查询返回的 `locations` 与收件候选分开。每行有 `region`、`location_type`、`location_name`、`holding_status` 和 `stamp`。`venue_name`、`location_detail`、`access_note` 用于现场说明。仅地点时戳名和种类为空。前端不得把这些字段当成邮编或邮寄地址，只有后端按条件生成的 `mail_office` 对象可用作独立的代收局。按场所反查的地点结果位于 `office_stamps.locations`。地点追问在当前会话按账号重新检索，避免复用已撤回线索。

`visit_places.json` 是编译时嵌入的公开地点资料。另可将 `POSTMARK_GUIDE_REFERENCES` 指向只读 JSON 数组，使用相同字段、标题与可验证的 HTTPS 原文地址。地点记录需明确持戳状态。仅核实地点时使用 `unconfirmed` 并省略 `keywords` 和 `stamp_kind`。有明确记录时每枚邮戳一行，`keywords` 的第一项为戳名，`stamp_kind` 填正式类别。未核实资料不提供代收入口。

登录且拥有信件管理权限的账号可调用 `POST /api/agent/office-stamps`，提交 `{"office":"样例路邮政所","region":"示例市","local_only":true}`。地区和仅查本地开关可选。返回 `choices` 时，保留原查询并传回选中项的 `office_id`（选中项的 `id` 值）。共享名录页面可直接传对应行的 `lookup_id`。服务端重新比对名称、地区和地址，已变更的选项需要重新查找。

结果按 `office`、`stamps`、`search_status` 返回。网页查询使用站点单独启用的百炼搜索，不传整段留言、收藏或个人联系方式。重复查询复用同一账号近期的结果，传 `refresh: true` 可刷新，仍受每分钟次数限制。该接口不创建信件。工作台通过 `POST /api/agent` 查询时，返回 `intent=office_stamps`，沿用当前账号的对话历史。

### 来源和日期

检索只使用公开关键词。对返回的新闻、政务和邮政公告，程序只尝试读取可识别的公开文章路径。单页限 1 MiB，不跟随跳转，不加载脚本或附属资源。超时或页面不可用时保留检索资料，正文不返回前端、不写入对话。相同来源缺失或矛盾时，不用邻近网点补位。

反查每个戳可带 `valid_from` 和 `valid_until`。两端日期都包含当天，使用北京时间。`expired`、`upcoming` 和 `period_review` 区分过期、尚未启用和待核对。缺失日期不表示永久有效。`motifs` 只列出报道中未逐枚指明戳种的图案，`unconfirmed_titles` 不包含原始跳转链接。

## 多轮上下文

`POST /api/agent` 使用原有 `conversation` 标识。服务端按照当前账号、安装版本和会话加载加密记录。可以提交 `previous` 保留手动编辑的草稿。查戳的 `guide` 和草稿会分别返回城市或县 `region`、目标图案 `stamp_name`、戳种 `stamp_kind`、定位地标 `landmark` 和网点所在地 `office_area`。兼容字段 `keyword` 优先使用目标戳名，其次使用地标。明确指定的邮局另存为 `office_hint`。

历史按时间顺序处理，界面分页不限制上下文。模型逐轮接收筛选后的近期消息，超过约 48 KiB 时附上早期目标索引（最多 12 KiB），引用早期目标时再由服务端恢复对应草稿。检查、寄出、回收的业务数据仅在站内使用。历史存储不可用时降级使用当前输入和上轮草稿。新对话使用独立编号，删除记录后不再从该段历史恢复。
