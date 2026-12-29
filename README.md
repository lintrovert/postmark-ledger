# 邮迹 · Postmark Ledger

求戳信、明信片与多人合寄管理。把一段留言整理成草稿，核对盖戳网点和物品数量，打印求戳信，收到回信后按人分寄。

**社区版 · V.0.1.89.beta**　[V.0.1.89.beta 预发布版](https://github.com/lintrovert/postmark-ledger/releases/tag/V.0.1.89.beta)。演示模式使用合成数据，不需要数据库或模型密钥。

[使用指南](next/README.md) · [安装与配置](next/server/README.md) · [数据库](next/DATABASE.md) · [迁移与备份](next/ops/README.md) · [HOTA 更新](next/HOTA.md) · [测试记录](next/TESTS.md) · [待办](next/TODO.md)

## 下载与试用

下表为本次 Beta 发行包。社区版仍使用 `community` 和独立的验签公钥，公开下载无需令牌。更新页标明发行版，拒绝旧标识和其他发行版的签名清单。

| 下载 | 运行方式 |
| --- | --- |
| [Windows x64](https://github.com/lintrovert/postmark-ledger/releases/download/V.0.1.89.beta/postmark-community-V.0.1.89.beta-windows-x64.zip) | 解压到独立目录，双击 `start-demo.cmd` |
| [Linux x64](https://github.com/lintrovert/postmark-ledger/releases/download/V.0.1.89.beta/postmark-community-V.0.1.89.beta-linux-x64.tar.gz) | 解压后在发行目录运行下方命令 |
| [源码包](https://github.com/lintrovert/postmark-ledger/releases/download/V.0.1.89.beta/postmark-community-V.0.1.89.beta-source.zip) | 前端使用 Vue 3、TypeScript 和 Naive UI，后端使用 Go 和 Gin |
| [SHA-256 校验文件](https://github.com/lintrovert/postmark-ledger/releases/download/V.0.1.89.beta/SHA256SUMS.txt) | 按文件名核对下载内容 |

```sh
chmod +x postmark postmark-migrate postmark-hota
./postmark -demo -addr 127.0.0.1:8094 -web web
```

打开 [本机工作台](http://localhost:8094/)，选择管理员或普通成员体验。演示服务只监听本机，重启清空数据。请勿开放到公网。

文件名含 `-hota-` 的 ZIP 仅供更新中心上传，`builds.json` 供核验版本与摘要。新安装请用上方完整包。

## 从一条留言开始

> 帮我寄两张明信片去南昌，一张盖风景日戳，一张盖普通日戳，收到后和上次的一起寄回来。

1. **在工作台查戳**　可以按戳名查网点，也可以输入邮局名反查有哪些戳。查看出处和使用期限，核对网点地址。地图距离只能说明位置。
2. **继续修改草稿**　补充「风景戳再加两张」或其他合寄人。默认参与人是本人。核对明细后点「确认新建求戳信」才会建单。
3. **寄送与打印**　地址和二维码分开打印，二维码标明总包或单件。求戳信与清单共用一个入口，可用 A4 纸或标签纸，另有外封贴纸。
4. **回收与分寄**　扫码核收，登记缺失或损坏。可将同一人的多封回信合并寄回，跟踪寄回批次和签收情况。

## V.0.1.89.beta 源码更新

- 系统更新中，切换通道、管理推送、改为手动检查或定期提醒可直接保存。只有授权自动更新时才要输入管理员密码。手动安装时确认版本即可。
- 本版只信任编译进程序的独立 RSA 验签公钥，不能在环境变量、文件或管理页面中替换。更换公钥须修改对应发行版的源码并重新编译。社区版公开下载无需令牌。版本使用 `0.1.89.beta`，界面显示 `V.0.1.89.beta`。旧协议升级时先备份并手动切换到本版完整安装包，保留配置和业务数据。详见[接入步骤](next/HOTA.md)。
- 数据库设置显示当前连接的加密状态、TLS 协议和密码套件。MySQL 环境连接支持指定 CA 和端点证书绑定。

## 日历与寄信提醒

- 工作台可打开邮戳日历，也可直接输入「查看近期提醒」或「查看合寄建议」。核对共同收件地址、戳日和分寄条件后再操作。
- 交寄计划随信保存。分别核对公示函寄地址、寄出日、预计抵达日和邮戳使用期，避免路上过期。
- 一篇公开攻略可逐枚核对，勾选后批量收藏。收藏可跟随信件进度，网点统计列出实际回信与盖戳反馈。寄回批次邮费可分到多封原信。
- 管理员可设置定期查戳的开始时间、频次和全站限额。站点和订阅均默认关闭，开启后百炼可能计费。

[本版使用方法](next/README.md) · [加密备份与恢复](next/ops/README.md) · [更新中心上传](next/HOTA.md)

## 安装和数据库

- **首装向导**　在完整发行目录运行 `./postmark -setup -addr 127.0.0.1:8091 -web web`。Windows 使用 `.\postmark.exe`。按本机控制台的一次性地址创建管理员。
- **数据库迁移**　支持 MySQL、MariaDB 与 PostgreSQL。已有站点可从「系统管理 → 数据库」连接独立空库，预检范围、确认库名、复制并校验，成功后切换，保留原库。详见[数据库说明](next/DATABASE.md)。
- **NPCTeam 更新中心**　更新源统一为 `otahelp.npcteam.com`。邮迹与 73Desk 共享 HOTA v1 协议，分别核验程序、发行版和签名。更新源尚未配置时，使用上方完整发行包手动升级。

## 站点设置

- **iPhone 主屏幕**　在 Safari 的共享菜单选择「添加到主屏幕」。从图标独立打开工作台，需要联网。
- **站点地址与 SSL**　已配置的站点地址优先，留空跟随访问地址。支持外部反代和内置证书管理。开启内置 SSL 后锁定协议、主机与端口，关闭后才可修改。
- **在线更新**　HOTA v1 使用同一份 RSA 签名清单检查和推送更新。稳定版与 Beta 分开，接收推送和自动安装默认关闭。更新失败可回退到上一可用版本。

## 从源码试用

准备 Go 1.27、Node.js 22.12 或更高版本及 npm。在仓库根目录运行以下命令。

```sh
cd next/web
npm ci
npm run build
cd ../server
go run . -demo -addr 127.0.0.1:8094 -web ../web/dist
```

## 正式使用

正式站点使用 MySQL、MariaDB 或 PostgreSQL 保存业务数据，SQLite FTS5 检索邮局名录。个人设置管理回邮地址和账号安全，系统管理负责全站模型、物流、成员权限与更新。

社区版支持百炼、DeepSeek 官方和小米 MiMo。预选百炼 Qwen Flash，外部模型默认关闭。留言理解与联网查戳可以分开设置。测试连接或开启联网检索可能产生服务商费用。

[legacy/php 分支](https://github.com/lintrovert/postmark-ledger/tree/legacy/php) 和 [php-final 标签](https://github.com/lintrovert/postmark-ledger/tree/php-final) 保留原版程序与文档。已有数据请先[备份并在隔离副本上验证](next/ops/README.md)。`-init` 仅用于新建的空库。

Powered By [NPCTeam](https://www.npcteam.com)
