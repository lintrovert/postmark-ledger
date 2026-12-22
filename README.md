# 邮迹 · Postmark Ledger

邮迹帮助集邮者整理求戳信、明信片与合寄记录。可以从一段留言开始，查找可能保管指定邮戳的网点，核对每个人的数量，打印求戳信和标签，再跟踪寄出、回收与分寄。

前端使用 Vue 3、TypeScript 和 Naive UI。Go 与 Gin 提供接口，MySQL 存储业务数据，SQLite FTS5 提供本地网点检索。

[使用说明](next/README.md) · [正式安装](next/server/README.md) · [迁移与备份](next/ops/README.md) · [测试](next/TESTS.md)

## 从源码试用

准备 Go 1.27、Node.js 22.12 或更高版本及 npm，在仓库根目录运行以下命令。

```sh
cd next/web
npm ci
npm run build
cd ../server
go run . -demo -addr 127.0.0.1:8094 -web ../web/dist
```

打开 [本机演示](http://localhost:8094/)，选择管理员或普通成员。演示使用合成数据，重启后清空，无需 MySQL 和模型密钥。请勿将演示服务对外开放。

## 工作台

- **查戳**　输入城市、地标和戳种，先看网点与出处。公开资料可能过期，寄出前请向网点核实当前可盖的戳种与函寄条件。
- **建单**　默认归本人，可追加合寄人。核对同一件加盖多种戳、分开盖戳或留作备用的数量，最后确认建单。
- **打印**　地址和二维码分开打印。求戳信与清单可以选择 A4 纸或贴纸，也可单独打印外封提示。
- **回收**　按总包或单件扫码核收，分配和跟踪寄回批次。
- **配置**　个人设置与系统管理分开。管理员可选择百炼、DeepSeek 官方或小米 MiMo。默认使用本地规则，联网检索另行设置。

## 从 PHP 版升级

[维护分支 legacy/php](https://github.com/lintrovert/postmark-ledger/tree/legacy/php) 保留 PHP 版源码和文档。[php-final](https://github.com/lintrovert/postmark-ledger/tree/php-final) 固定了切换前的版本。

升级前先备份原有站点、数据库、名录和配置，在隔离副本上验证账号、网点和业务记录。请勿把新安装命令用于旧数据库，也不要让两套服务同时写入同一个业务库。

Powered By [NPCTeam](https://www.npcteam.com)
