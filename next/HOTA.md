# 邮迹在线更新与 HOTA v1

## 使用更新页

登录站点管理员账号，打开「系统管理 → 系统更新」。新安装默认选择稳定版、手动检查，接收推送关闭。未配置受信任的发布公钥时，可以查看当前版本和更新日志，无法下载、接收或安装更新。演示服务不会连接更新源。

- **手动检查**  点击「检查更新」，阅读版本、时间、大小和更新说明。选择「暂不更新」会跳过该通道的这个包，之后仍可手动安装。选择「立即更新」并确认管理员密码后，系统才会切换服务。
- **定期提醒**  服务启动两分钟后开始检查，此后每六小时一次。登录管理员会在顶部铃铛看到新版本，普通成员只看到已经安装的版本记录。
- **自动更新**  管理员须在保存时明确勾选授权，并输入当前密码。计划检查或接收有效推送后可自动安装，期间服务会短暂重启。切换通道不会降级，暂缓的包或回滚过的同一构建不会自动反复安装。
- **接收更新推送**  独立开关。开启后可复制本站的接收地址。地址优先使用「站点与页脚」保存的站点地址，留空才使用当前浏览器的来源。推送不会替管理员切换更新策略。

## NPCTeam 更新中心的产品分流

| 产品 | app | domain | edition | 专用字段 |
| --- | --- | --- | --- | --- |
| 邮迹 | `postmark-ledger` | `otahelp.npcteam.com` | `community` 或 `personal` | `platform`、`build`、`minimum_build` |
| 73Desk | `73desk` | `otahelp.npcteam.com` | `standard` 或 `private` | `schema` |

`domain` 是固定的更新源主机名。安装站点可以有自己的 IP 或域名。更新源统一使用 `otahelp.npcteam.com`。服务端按 `/{app}/v1/` 分流。邮迹使用 `/postmark-ledger/v1/`，73Desk 使用 `/73desk/v1/`。同域不授予跨应用安装权限。各程序、发行版使用各自的离线发布密钥，私有包只对授权对象开放。任何一条路由不得把私有内容回退到公共目录。

### 站点接收协议

只使用 `POST /api/hota/push`，类型为 `application/json`，请求体上限 65,536 字节。将更新源上对应的 **latest.json 原文件** 作为请求体，不加外层业务对象。站点不接受 URL、执行命令、密钥或强制升级参数。

外层 JSON 只有 `payload` 和 `signature` 两个字符串。`payload` 为原始 UTF-8 JSON 清单的标准 Base64。`signature` 为对该原文执行 RSA-SHA256（PKCS#1 v1.5）签名后的标准 Base64。先对解码后的字节验签，再解析内容。不要改写空白、转义、字段顺序或换行。主动检查和被动接收共用同一个解析器和信任根。

| 清单字段 | 约束 |
| --- | --- |
| `format` | 整数 1 |
| `app`、`domain`、`edition` | 与当前安装包固定标识完全一致，域名不带协议、端口、路径 |
| `channel`、`version` | `release` 用 `x.y.z`，`beta` 用 `x.y.z-beta.n`，n 为正整数 |
| `published`、`expires` | Unix 秒。发布时间最多允许提前 300 秒，签发工具默认有效期 90 天 |
| `notes` | 最多 6,000 个字符的纯文本，不执行 HTML |
| `bytes`、`sha256` | 对应安装包长度和 64 位小写十六进制摘要。邮迹最大压缩包为 64 MiB |
| `platform` | 邮迹为 `linux-amd64` 或 `windows-amd64` |
| `build`、`minimum_build` | 目标构建号和允许直接升级的最低构建号。版本及构建号均须向前推进 |

接收成功或重复返回 `204`，关闭或未就绪返回 `404`，请求方法不符返回 `405`，媒体类型不符返回 `415`，空请求或超限返回 `400`，签名、目标、版本或清单不符返回 `403`。接收器不使用浏览器会话，也不设置登录 Cookie。重复投递不能清除已暂缓的选择。

## 在服务器上启用

1. 设置 `POSTMARK_HOTA_DIR` 为安装实例独占的绝对目录。须在网页与发行目录之外，重启后持久可用，允许服务账号读、写和启动已验签的程序。Unix 目录权限为 `0700`。Windows 只给运行账号及管理员访问权限。
2. 通过可信渠道单独核对并安装本产品的 RSA 公钥。将 `POSTMARK_HOTA_PUBLIC_KEY` **显式设置为该公钥文件的绝对路径**。公钥为 PEM 格式的 `PUBLIC KEY`，支持 2048 到 8192 位。未指定、无法解析或非 RSA 时关闭更新。不会扫描旧配置或目录来自动授予安装权限。
3. `personal` 发行版另需 `POSTMARK_HOTA_TOKEN`，由服务端向私有包源发送 Bearer 授权。此值不进前端、通知、公开包或日志。更新源必须在服务器侧限制私有目录访问。
4. 使用固定回环端口和 `-web web` 启动正式程序。满足上述条件时，启动器托管服务并执行健康检查。Nginx 代理保留 `/api/hota/push` 并按[服务端说明](server/README.md)覆盖转发头。调整启动配置后先验证，接收和自动安装仍需管理员分别开启。

## 交给 NPCTeam 更新中心自动签名

使用本次发布中的 `*-hota-linux-amd64.zip` 或 `*-hota-windows-amd64.zip`。只可上传对应发行版和平台的更新 ZIP。完整安装包、源码包、`builds.json` 和 `SHA256SUMS.txt` 不可作为程序包上传。构建记录列出更新 ZIP、主程序摘要、版本、数字构建号、最低构建号、通道和更新说明，供发布者在可信的发行渠道核对。记录不能代替更新中心签名。

从已经解压的正式发行目录自行制包可运行以下命令。输出目录必须是新路径。

```sh
./postmark-hota prepare /offline/candidate ./ linux-amd64
```

该命令检查编译模块、操作系统、架构、版本和内嵌构建号，生成 `package.zip` 与 `build.json`，不使用发布私钥、不联网、不创建 `latest.json`。选择更新中心的邮迹条目以及匹配的发行版和平台。按记录填写 `beta`、`2.0.0-beta.83`、`20803`、`20801`，上传更新包并核对摘要、日志和目标范围。管理员确认后由更新中心签署同一份 `latest.json`。站点通过独立可信渠道核对对应公钥及指纹，保持客户端对签名、来源、目标、降级和回滚的所有检查。

如需联合验收，先将 `POSTMARK_TEST_HUB` 指向受信任的本机更新中心 v0.3.0 测试程序。在仓库根目录执行 `node next/tests/hub.cjs <prepare输出目录>`。会启动独立回环进程和全新临时目录，仅测试发布至该本机实例，不创建外部订阅。可用 `POSTMARK_TEST_SIGNED` 指向空的测试目录，保留临时签名清单及验签公钥供 `go test ./internal/hota -run TestManagedBuild` 二次验证。该目录不能用于正式信任配置。

## 离线发布

在离线发布机运行发行包的 `postmark-hota`。Windows 使用 `postmark-hota.exe`。使用源码时在 `next/server` 将命令替换为 `go run ./cmd/hota`。工具只生成文件，不联网、不推送。请把密钥目录放在仓库和网站之外，并单独保管备份。

```sh
./postmark-hota keys /offline/letter-keys
./postmark-hota pack beta 2.0.0-beta.83 /offline/notes.txt /offline/letter-keys/publisher.pem /offline/feed /build/linux linux-amd64
./postmark-hota pack beta 2.0.0-beta.83 /offline/notes.txt /offline/letter-keys/publisher.pem /offline/feed /build/windows windows-amd64
```

`keys` 创建 3072 位 RSA 密钥对。仅分发 `hota-publisher.pub`，私钥 `publisher.pem` 永远留在离线发布机。`pack` 的参数依次是通道、版本、更新说明文件、签名私钥、输出目录、已解压的发行目录和目标平台。说明文件位置填 `-` 可使用内置更新日志。程序包的产品、发行版、版本和目标平台必须与发布工具匹配。使用新输出目录，避免覆盖已有文件。通道版本发布后禁止替换同版本的包。

邮迹的固定发布目录为 `https://otahelp.npcteam.com/postmark-ledger/v1/{edition}/{channel}/{platform}/`。先发布 `{sha256}.zip`，最后发布 `latest.json`。站点从该目录 GET 清单。通知分发端将同一文件原样 POST 给订阅者。下载不跟随重定向。GitHub 的完整发行包用于初装或手工部署，HOTA 更新包仅含主程序和构建后的网页。

## 切换与恢复

更换更新域名后，旧客户端需先手动升级到信任新域名的版本。不要向旧服务注入未签名地址。

安装前再次检查签名清单与管理员确认的原文、签名和包摘要，并限制解压路径、文件种类和总量。启动器在独立目录加载新版，检查进程身份、版本、站点接口和首页。连续通过三轮才保存新版本。校验失败不切换，启动失败恢复上一可用版本。遇到「回滚」提示后先核查运行权限、磁盘、监听和数据库连通性，再决定是否重试。

更新器不迁移数据库，不替换配置、上传数据、证书或离线工具。跨库结构升级应由管理员在完成备份和隔离验证后另行处理。保留基础发行目录与更新状态目录，不要在运行中手工替换文件。
