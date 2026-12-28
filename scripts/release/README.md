# 维护者发布

1. 从 main 开发，保留同步规范规定的 IKUN 二开边界。
2. 修改 `backend/cmd/server/VERSION`、`frontend/package.json`，补充 `changelog/<版本>/CHANGELOG.md`。
3. 运行更新、迁移、认证与现有功能回归。
4. 提交并推送 main，创建匹配的 `vX.Y.Z` 标签并推送。
5. GitHub Actions 自动构建前端、Linux amd64 和 arm64 的二进制与容器镜像，附带完整源码；用仓库 Secret `IKUN_RELEASE_SIGNING_KEY` 签名后发布 Release。

```bash
git tag -a v1.3.17 -m "IKUN2api 1.3.17"
git push origin main v1.3.17
```

可先手动运行“发布 IKUN2api”，保持 dry_run=true。它构建并验证全部产物，但不创建正式 Release 或更新 latest 镜像。

签名私钥不能进入源码、日志、Release 或普通产物。客户端内置固定公钥；轮换须先发过渡版本，不能直接换钥导致旧版无法更新。

禁止修改已应用 SQL。每次涉及迁移的升级，必须用带数据的旧版本库演练，核对账号、余额、Key、订阅、历史记录和配置，并测试失败路径。不得通过覆盖迁移 checksum 放宽兼容校验。

## 网页完整性检查

源码镜像统一从仓库根目录构建，例如 `docker build -f Dockerfile -t ikun2api:local .`。
`backend/Dockerfile` 与 `deploy/Dockerfile` 同样要求以仓库根目录作为 context，不再产出缺少网页的纯后端镜像。

发行包构建前运行 `python3 scripts/release/verify_frontend.py`，验证后台及生图工作室的入口和引用资源。
镜像发布前运行 `python3 scripts/release/smoke_frontend.py --image <镜像> --version <版本>`，在临时无数据容器内实际检查首页、登录页、管理页及 JS/CSS。测试不会连接生产数据库或调用模型。

## 生产网关上传前校验

从目标提交的 Git 工作树编译。打包脚本启用 `-buildvcs=true`，用 `go version -m -json` 读取产物内的 `vcs.revision`，与发布选定的完整 Git 提交号逐字比较。源码归档缺少 Git 元数据时，打包会失败。

生产发布目录沿用 `gateway` 和 `manifest.json`（含 `revision`、`sha256`）。在持有 Go 工具链的发布机上执行以下命令，将 `staging` 和目录替换为本次发布的 SSH 主机和专用暂存目录。

```bash
set -e
commit=$(git rev-parse HEAD)
python3 scripts/release/upload-gateway.py ./stage --commit "$commit" \
  --destination "staging:releases/ikun-release-$commit/"
```

上传脚本对待传文件的私有副本校验二进制提交号、清单提交号和 SHA-256，全部通过后才调用 SCP。上传成功后再执行服务器的候选预检和切换。编排脚本使用 `set -e` 或 `&&` 传递失败状态。
