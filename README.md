# 邮迹 · Postmark Ledger

管理求戳信、明信片和多人合寄。用一句留言起草，核对盖戳网点和数量后建单，打印求戳信，收到回信后核收并按人分寄。

[使用指南](next/README.md) · [安装与配置](next/server/README.md) · [数据库](next/DATABASE.md) · [迁移与备份](next/ops/README.md) · [在线更新](next/HOTA.md) · [测试记录](next/TESTS.md) · [待办](next/TODO.md)

## 能做什么

- **查戳**　按戳名找网点，或输入邮局名反查有哪些戳。结果附出处和使用期限，超过期限或仅限现场的戳不能直接求戳。
- **建单**　在草稿里补充物品、数量和合寄人，确认后才会建单。
- **打印**　收件地址、二维码、求戳信、清单和外封贴纸分开打印，支持 A4 纸和标签纸。
- **核收与分寄**　扫码核收，登记缺失或损坏，再按参与人合并寄回，跟踪批次和邮费。
- **日历与收藏**　查看交寄期限和合寄建议，收藏想求的戳，订阅地区或邮局的新资料。

## 试用

从[发行页](https://github.com/lintrovert/postmark-ledger/releases)下载对应系统的安装包，并用同页的 `SHA256SUMS.txt` 核对文件。

- **Windows x64**　解压到独立目录，双击 `start-demo.cmd`。
- **Linux x64**　解压后在发行目录运行以下命令。

```sh
chmod +x postmark postmark-migrate postmark-hota
./postmark -demo -addr 127.0.0.1:8094 -web web
```

打开[本机工作台](http://localhost:8094/)，选择管理员或普通成员体验。演示使用合成数据，不需要数据库或模型密钥，重启后清空。请勿把演示服务开放到公网。文件名含 `-hota-` 的 ZIP 只供更新中心上传，不用于安装。

## 正式安装

1. 准备一个空的 MySQL、MariaDB 或 PostgreSQL 数据库。
2. 在发行目录运行 `./postmark -setup -addr 127.0.0.1:8091 -web web`，Windows 使用 `.\postmark.exe`。
3. 打开控制台给出的一次性地址，测试连接并创建管理员。

HTTPS 可由反向代理提供，也可使用内置证书管理，见[服务端说明](next/server/README.md)。已有数据请先[备份并在副本上验证](next/ops/README.md)，再用[后台迁移](next/DATABASE.md)切换数据库。

外部模型默认关闭，支持百炼、DeepSeek 和小米 MiMo。留言理解和联网查戳分开设置，开启后可能产生服务商费用。

## 从源码运行

需要 Go 1.27、Node.js 22.12 或更高版本及 npm。前端使用 Vue 3、TypeScript 和 Naive UI，后端使用 Go 和 Gin。

```sh
cd next/web
npm ci
npm run build
cd ../server
go run . -demo -addr 127.0.0.1:8094 -web ../web/dist
```

## 目录

| 位置 | 内容 |
| --- | --- |
| `next/web` | 前端 |
| `next/server` | Go 服务端 |
| `next/ops` | 迁移与备份工具 |
| `database` | 建表脚本和邮局名录 |

旧 PHP 版保留在 [legacy/php 分支](https://github.com/lintrovert/postmark-ledger/tree/legacy/php)和 [php-final 标签](https://github.com/lintrovert/postmark-ledger/tree/php-final)。

Powered By [NPCTeam](https://www.npcteam.com)
