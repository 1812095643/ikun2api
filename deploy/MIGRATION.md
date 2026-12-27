# Sub2API 迁入 IKUN2api

迁入只替换应用程序，复用原 PostgreSQL、Redis、账号、余额、API Key、订阅、历史用量与数据目录。保留原 JWT、TOTP 和加密配置，不需要导出账号再重建。

## 一键迁入

在原服务器运行；Docker 部署请先进入原 Compose 目录：

```bash
curl -fsSL https://raw.githubusercontent.com/1812095643/ikun2api/main/deploy/migrate.sh | sudo bash
```

原 systemd 服务名默认为 `sub2api`；自定义名称可指定：

```bash
curl -fsSL https://raw.githubusercontent.com/1812095643/ikun2api/main/deploy/migrate.sh | sudo bash -s -- --mode systemd --service sub2api
```

指定原 Compose 文件和服务名：

```bash
curl -fsSL https://raw.githubusercontent.com/1812095643/ikun2api/main/deploy/migrate.sh | sudo bash -s -- --mode compose --compose-file ./docker-compose.yml --compose-service sub2api
```

可多次传入 `--compose-file`，顺序与原部署一致。`--check` 只下载校验并做只读兼容检查，不停服。`--version v1.3.18` 可固定版本。

## 切换顺序

1. 获取正式 GitHub Release，校验 Ed25519 签名、SHA-256 和程序版本。
2. 使用原运行环境读取原配置，只读核对已应用的迁移名称与校验和。
3. 停止原应用，备份完整数据库、数据目录和运行环境。不停止 PostgreSQL 或 Redis。
4. systemd 只新增独立 drop-in；Compose 只新增 `ikun2api.override.yml`。原服务文件、`.env`、数据库名和持久化卷不改名。
5. 在维护状态启动 IKUN，执行增量迁移、健康检查与业务数据摘要比对，通过后恢复访问。
6. 失败时恢复本次数据库快照，撤回本次应用覆盖配置并启动原程序。脚本不执行 `down -v`、删除数据库或重建密钥。

## 备份位置

- systemd：`/opt/ikun2api-switch-backups/<UTC时间>/`。
- Compose：原应用数据卷内 `/app/data/ikun-switch-backups/<UTC时间>/`。
- 后续网页更新：运行程序旁的 `upgrade-backups/`。

备份包含账号及密钥，目录权限为 0700、文件为 0600，请勿公开上传。

## 后续更新

管理员点击左上角版本号 → **检查更新** → **备份并一键更新**。系统只安装本仓库签名的正式发布包，完成兼容检查、备份和程序替换后自动重启，无需克隆源码或合并代码。

从 1.3.26 或更早版本升级，如果出现 `existing requests did not drain`，请先关闭其他浏览器或标签页里的后台实时监控，并等待当前 API 请求完成，再在更新弹窗重试。旧版本的更新逻辑随正在运行的程序执行，下载新版不会立即替换这段逻辑；1.3.27 起会自动关闭监控连接，1.3.28 起为业务请求提供 5 分钟排空窗口。排空超时只停止本次更新，不会强行中断业务请求，也不会跳过备份。

Compose 的运行程序保存在原数据卷的 `runtime/` 下，同一镜像的容器重启或重建会保留网页更新后的程序。后续手动操作 Compose 时须带上覆盖文件：

```bash
docker compose -f docker-compose.yml -f ikun2api.override.yml up -d
```

镜像注册表不可用时，迁入脚本自动获取同一 GitHub Release 的签名离线镜像包，不需要另配注册表账号。

## 兼容边界

IKUN2api 3.0.6 同步 Sub2API 0.2.33，迁移 325 放宽用量明细的图片尺寸约束，允许 8K，保留视频豁免，不回扫存量记录。仅支持已有 IKUN2api 实例升级，不支持直接迁入官方 0.2.33 数据库。

同步 Sub2API 0.2.32 包含 0.2.31 的分组图片 8K 定价迁移（本站编号 319），新增可空字段，不改写已有定价。升级范围仍限已有 IKUN2api 实例，不支持直接迁入官方 0.2.32 数据库。

IKUN2api 2.0.8 支持从现有 IKUN2api 2.0.7 原地升级。本版不新增数据库迁移，升级前请备份 PostgreSQL、配置和持久化目录。默认只保留最近一份校验通过的网页更新备份，可在「版本与更新」面板调整。

IKUN2api 2.0.7 支持从现有 IKUN2api 2.0.6 原地升级。本版不新增数据库迁移，升级前请备份 PostgreSQL、配置和持久化目录。

IKUN2api 2.0.6 支持从现有 IKUN2api 2.0.4 原地升级。升级前请备份 PostgreSQL、配置和持久化目录。新版可在「版本与更新」中查看升级进度，程序就绪后按提示重启。

IKUN2api 2.0.4 面向现有 IKUN2api 2.0.3 原地升级。本版不新增数据库迁移，升级前仍请备份 PostgreSQL、配置和持久化目录。网页对话的启用方式见 2.0.4 更新日志。

IKUN2api 2.0.3 面向现有 IKUN2api 2.0.1 原地升级。升级前备份 PostgreSQL、配置和持久化目录。第 307 号迁移增加网页对话计费归属，网页对话默认关闭，启用方式见 2.0.3 更新日志。

IKUN2api 2.0.1 支持从现有 IKUN2api 1.8.18 和 2.0.0 原地升级，保留数据库、配置和持久化目录。首次从 1.8.18 升级到 2.0.1 时会执行发票、渠道监控和个人通知相关数据库迁移。升级前请备份 PostgreSQL、配置和持久化目录，并保留迁移记录。合入官方 Sub2API 0.2.29 的代码不代表支持直接迁入该版本的数据库。

如需全站重新登录，在停服切换时将 `jwt.invalidate_before` 设置为服务器当前的 Unix 秒数（不是毫秒），所有实例保持相同值。早于这一时间的面板登录和续期均会失效，API 密钥不受影响。默认值 `0` 不主动撤销登录。请保留该时间，不要每次启动重新生成，也不要调小或清空，以免恢复旧登录。

历史升级说明（IKUN2api 1.8.17）：支持从 IKUN2api 1.8.16 原地升级。官方 Sub2API 0.2.28 的数据库不能直接迁入，该版本会检查迁移记录并在写入前停止。请保留原数据库和迁移记录。

官方迁入的历史演练使用 Sub2API 0.2.21 数据结构。未知二开迁移、更新版数据结构、校验和冲突、特殊启动参数或多网络部署会停止自动迁入，需要单独核对。多实例共享数据库须先协调停止所有实例，当前一键脚本仅适用于单实例。不要绕过预检强制切换。

迁移是向前执行的。运行 IKUN 一段时间后，不能只换回旧程序就当作完整数据回退；需评估后来产生的数据，选择兼容版本或明确恢复时间点。
