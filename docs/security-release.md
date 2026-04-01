# 上线安全检查

更新：2026-11-13。本文记录安全修复与上线条件，不是完整渗透测试报告，也不代表云端已验收。

## 安全修复

1. 删除未配置管理员认证时的本机免登录回退。即使来源为回环地址或请求带伪造代理头，后台也返回 503；已有密码登录或明确配置的旧 Token 仍须验证。
2. 根目录新增 Apache 白名单，只开放首页、安装器、API 和前端静态资源。日志、配置、SQL、测试、文档、备份、隐藏文件及任意其他 PHP 不对外开放。Nginx 提供等效配置片段。
3. PHP 本地预览增加 `dev-router.php` 白名单。仅运行 `php -S ... -t .` 不会读取 `.htaccess`，不得再用该方式暴露整个项目。
4. API 统一添加禁止缓存、禁止 MIME 猜测、禁止被 iframe 嵌入和不发送 Referrer 的响应头。CSP 当前仅限制嵌入、base 和 object，不声称已提供完整脚本 XSS 防护。
5. 普通请求最多 1MB，multipart 上传请求最多 10MB；单张图片原有 8MB 和像素限制继续保留。JSON 必须为对象且最多 32 层，拒绝标量、数组及畸形编码，登录路由复用同一受限解析结果。
6. 公开签收 Token 必须为 32 位小写十六进制。数组、超长和换行参数在查询之前拒绝；公开签收异常只记录异常类别，不输出数据库异常正文。
7. 普通账号的 Wavelog 自定义连接使用全局单播地址校验，补拒绝共享地址段、测试网段、组播、IPv4 映射及 NAT64 等目标。保存时校验字面 IP，连接时校验所有 DNS 结果并继续使用已有 IP 固定机制。主管理员明确授权的可信内网连接仍然保留，因此仍需要服务器出口防火墙。

## Web 服务器配置

### Apache 2.4

部署必须包含根目录 `.htaccess`。启用 `mod_rewrite`、`mod_headers`、`mod_authz_core`，站点目录需要 `AllowOverride All` 或等效的明确授权。PHP 必须正确执行，不能作为静态文件提供；保持目录列表关闭。规则采用默认拒绝，不要为了消除 403 删除规则。

Apache 忽略 `.htaccess` 时，应用 PHP 代码无法保护静态日志、文档等文件。必须用下面的 HTTP 验收确认实际生效。[Apache 配置作用域说明](https://httpd.apache.org/docs/2.4/sections.html)

### Nginx / PHP-FPM

将 `deploy/nginx-locations.conf` 放进站点 `server` 配置，修改 PHP-FPM socket 为实际版本，根目录指向本项目。片段按根路径部署设计；子目录部署必须同步修改路径并重新验收。

该片段应替代站点原有宽泛 PHP/static location，不能简单追加在会优先匹配的旧规则后。不得保留放行整个 `backend/` 的 `^~` location。执行 `nginx -t` 后重载，并按下表验收。此片段不包含域名、TLS 证书或 HTTP 到 HTTPS 跳转，需要在站点层配置。[Nginx location 与 try_files](https://nginx.org/en/docs/http/ngx_http_core_module.html)

### 本地预览

```powershell
D:\xampp\php\php.exe -d extension=gd -d upload_max_filesize=8M -d post_max_size=10M -S 127.0.0.1:8090 -t . dev-router.php
```

仅绑定回环。当前预览已使用此入口，日志移至系统临时目录 `qsl-preview-secure.*.log`。开发路由不是生产 Web 服务器的替代品。

## 上线前必须完成

- [ ] 使用受支持的 PHP 8.2+ 修订版本，启用 HTTPS、正确的 PHP 执行器，生产 `display_errors=Off`、`log_errors=On`，错误日志放在 Web 根目录之外。
- [ ] 上传白名单运行文件，不上传 `tests/`、本机日志、备份或包含历史连接资料的文档；数据库迁移 SQL 保留在磁盘，但禁止 HTTP 访问。
- [ ] 首次安装前限制安装器仅由部署者访问（站点 IP 白名单或服务器级认证）。安装完成确认 `backend/install.lock` 存在，生产额外禁用 `install.php`；受控重装时再临时放行。
- [ ] 新部署与现站迁移分开处理：迁移必须保留现有运行密钥、配置、安装锁及数据库的一致性，不得用示例密钥覆盖，不得把真实配置公开到前端。
- [ ] 轮换曾在聊天或旧文档中明文出现过的管理员、数据库、SMTP 密码及 API Token，更新后逐项测试。加密存储不能撤销已经泄露的旧凭据。
- [ ] 前后端分域时设置明确 CORS 允许来源；确认 `frontend/config.js` 只有公开配置，`adminToken` 为空。
- [ ] 限制本站数据库权限、Wavelog 数据库台站与写权限；数据库跨公网连接启用 TLS/受控网络。应用连接诊断成功不代表数据库链路已加密。
- [ ] 对应用进程设置出口防火墙，禁止云元数据、未授权内网和管理端口；可信主管理员覆盖内网配置需要人工复核。
- [ ] 完成一次云端加密备份与隔离恢复，保管离线私钥，确认可恢复而不仅是备份命令成功。
- [ ] 云端验证登录、找回密码自动投递、上传和打印预览；真实发信测试须由站点持有人授权。

## HTTP 验收

不带登录凭据检查。不要对未受保护的站点试运行测试 PHP 文件。

| 路径/请求 | 预期 |
| --- | --- |
| `/frontend/login.html` 与前端 JS/CSS | 200，正确 MIME；不是源代码下载 |
| `/backend/api/cards.php` | 已安装站点 401；功能限制场景可为 403；不能返回业务数据 |
| `/backend/config.php`、`/backend/lib/bootstrap.php` | 403/404 |
| `/database/schema.sql`、`/README.md` | 403/404 |
| `/tests/shipment-layout-ui.cjs`、`/php-server-preview.err.log` | 403/404 |
| `/.env`、`/.htaccess`、`/frontend/config.js.bak` | 403/404 |
| `/backend/api/cards.php/extra` | 403/404，不能按 PATH_INFO 绕过 |
| `/install.php`（安装完成后） | 403/404 |
| API 响应 | `Cache-Control: no-store`、`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer` |

若任一配置/测试/日志路径返回 200，先停止开放注册并修复服务器规则，不要把“PHP 返回空白页”当成目录已封禁。

## 测试范围

- `tests/http-security-smoke.php`：临时站点验证路由、目录拒绝、认证、请求边界、Token 参数；真实 Apache 验证 `.htaccess` 和静态资源规则，Apache fixture 不测试 PHP handler。
- `tests/integration-network-smoke.php`：无外部连接的 IPv4/IPv6 地址策略和可信例外测试。公网判断使用 PHP 8.2 的全局地址标记，并额外排除组播/非全局单播。[PHP 验证标记](https://www.php.net/manual/en/filter.constants.validation.php)
- `platform-smoke.php`、`install-smoke.php`、`password-recovery-smoke.php`：临时数据库验证多账号、安装、登录、签收、邮箱与密码恢复。邮件使用模拟实现。
- `integration-diagnostics-smoke.php`、`shipment-layout-ui.cjs`：连接诊断兼容性、受保护入口下的前端资源和打印预览。

测试在隔离环境中进行。Nginx/PHP-FPM、云端 TLS、出口防火墙、真实数据库 TLS 与恢复演练尚未验证。后续仍需检查公开接口的总体滥用防护、存储/发信配额、依赖版本与更完整的 XSS/CSP 策略；在这些边界确认前先保持注册关闭或仅使用受控邀请码。
