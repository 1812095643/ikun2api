# 管理员 AI 助理：内置模式与可选的 Linux 隔离部署

普通安装直接在「系统设置 → 功能开关 → AI 助理」配置和启停，默认关闭，无需设置 AI_ASSISTANT_ENABLED。内置模式在 Go 服务进程中处理固定的模型协议，不启动外部程序，不提供系统命令权限。共享本地库位于服务数据目录的 admin-assistant/assistant.db，主库上限 1 GiB。迁移站点时应停机并保留该目录及其权限，不能用空库替换已绑定的存储。

以下步骤仅适用于需要独立 Pi 进程的 Linux 站点。指定 AI_ASSISTANT_DATA_DIR 后只允许隔离模式，校验不通过不会回退到内置模式。独立 ext4/XFS 本地文件系统容量上限为 4,800,000,000 字节；少于 256 MiB 或大于上限均保持关闭。不要把共享数据库、网络盘、tmpfs、容器叠加层或应用工作目录当作隔离挂载。

以下示例使用专用 loop 文件，不会格式化现有磁盘分区。执行前确认 /var/lib 所在文件系统有至少 4.8 GB 可用空间。已有独立逻辑卷的部署可以用其挂载替代 loop 文件，但必须保留容量上限。

```sh
install -d -o root -g root -m 0755 /var/lib/ikun-assistant
truncate -s 4800000000 /var/lib/ikun-assistant-volume.img
mkfs.ext4 -F /var/lib/ikun-assistant-volume.img
mount -o loop,nosuid,nodev /var/lib/ikun-assistant-volume.img /var/lib/ikun-assistant
```

把镜像 UUID 写入 /etc/fstab，确保网关启动前挂载完成。不要直接把下面模板写入 fstab 后忽略 UUID 替换：

```text
UUID=<ikun-assistant-filesystem-uuid> /var/lib/ikun-assistant ext4 loop,nosuid,nodev,noatime 0 2
```

## 放置 Worker 只读运行根

使用可信构建环境构建项目自带的最小 Worker 镜像；不要使用浮动标签或来历不明的 Node 镜像：

```sh
docker build --pull=false -f apps/assistant-worker/Dockerfile -t ikun-assistant-worker:release .
docker create --name ikun-assistant-worker-root ikun-assistant-worker:release
install -d -o root -g root -m 0755 /var/lib/ikun-assistant/rootfs
docker export ikun-assistant-worker-root | tar -xpf - -C /var/lib/ikun-assistant/rootfs
docker rm ikun-assistant-worker-root
```

如果构建器本地没有锁定的基础镜像，先经受控镜像流程补齐并核对其摘要；生产更新不得静默拉取最新基础镜像。运行根必须由 root 拥有且 Worker 用户不可写。部署后核对：

- /var/lib/ikun-assistant 是独立本地 ext4/XFS 挂载，实际容量小于等于 4,800,000,000 字节。
- rootfs/usr/local/bin/node 和 rootfs/opt/assistant/worker.mjs 均为 root 所有的只读常规文件。
- data 为 ikun2api:ikun2api 的 0700 目录，ipc 及两个 Worker IPC 子目录由 tmpfiles 以定义权限创建。
- Worker 服务保持 PrivateNetwork=yes、无能力集、无新增地址族，仅 Go 协调器可用本地 Unix socket 通信；模型凭据不会进入 Worker 文件或进程参数。

## 安装并验证 systemd 单元

把本目录 sysusers.conf 和 tmpfiles.conf 安装到发行版相应的 systemd 配置目录，把 ikun-assistant@.service 放入系统服务目录，并把 ikun2api.service.d/assistant.conf 合并到现有网关服务 drop-in。不要覆盖站点原有 systemd drop-in。

```sh
systemd-sysusers
systemd-tmpfiles --create
systemctl daemon-reload
systemd-analyze verify /usr/lib/systemd/system/ikun-assistant@.service
systemctl start ikun-assistant@meijiaoyang.service ikun-assistant@zhengxiatou.service
```

仅在两个 Worker 服务均通过隔离检查、网关显示 AI 助理已就绪后，管理员再从站内启用总开关。更新、重启或更换挂载失败时保持关闭，先修复本地 IPC 和文件系统，不以环境变量跳过 verifyMount。

关闭时先在系统中撤销外部机器人绑定并停用助理，再停止 Worker。回滚应用不得复用未确认身份的旧绑定；5 GB 范围是两个 Worker、共享数据库、IPC 和运行根的共同上限，不是每个 Agent 的独立配额。

本机 Windows 预览不能验证 Linux 挂载容量、systemd namespace、内核 seccomp 或实际企业平台事件权限；这些项目必须在目标 Linux 主机和平台测试应用上单独验收。
