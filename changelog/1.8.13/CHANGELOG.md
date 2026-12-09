# IKUN2api 1.8.13

- 修复 Claude Web 思考强度转发。Messages、Chat Completions 和 Responses 入口会将用户选择的档位传到对应的生成请求，同一会话内可逐轮调整。
- 未指定档位时默认使用 `xhigh`。实际档位遵守分组上限和模型支持范围，重放时沿用原轮次记录的实际档位。

GitHub 提供 Linux amd64、arm64 更新包和容器镜像。本次升级无需新增数据库迁移。
