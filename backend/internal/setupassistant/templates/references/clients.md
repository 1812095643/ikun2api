# 本机配置和核验

导入前确认系统已将 ccswitch 或 magpie 协议关联到可信的对应应用。若系统提示无处理程序、应用身份不符或指向未知程序，停止导入，先通过官方安装包修复。

先通过应用界面记下原供应商名称、模型及开关状态，不记录密钥。用户已有相同的本站对话供应商时，核对页面的 Key 编号及生效模型，一致则直接选用，不重复导入。需要覆盖已有配置时先说明影响，保留恢复方式。不要清空现有供应商、退出登录、重置应用、修改其他 Agent 或直接改数据库。

## CC Switch

1. 在「应用」里找到 Codex，打开「在侧栏显示」，进入 Codex。若电脑没有 Codex，提醒用户先安装或启动自己的 Codex，保留当前进度。
2. 在向导点击「导入到 CC Switch」。允许打开应用，核对应用为 Codex、供应商名称与网页一致、地址为 @@API@@/v1、协议为 OpenAI Responses、模型与向导一致。确认「导入后立即切换」已选，完成导入。若弹窗不带开关，导入后在 Codex 标签中找到同名供应商并点「启用」或「切换」。需要确认切换对原登录的影响时让用户确认，优先保留原登录。
3. 在 Codex 页面选择「路由 → 开始路由 → 确认开始路由」。确认供应商显示「路由中」，到设置的本地路由核实 Codex 已接管。旧版在设置的本地路由或代理中打开总开关和 Codex。只启用 Codex，不开启外部局域网监听。若原服务允许外部访问，先说明风险。
4. 返回核对当前供应商、模型、服务运行状态和 Codex 开关。保持 CC Switch 运行，完全退出后重新启动 Codex。导入链接只能预选切换，不能证明代理已开启。若开关不可用、端口占用或系统要求权限，提示用户完成页面所示操作，未核对前不报成功。
5. 恢复时按原有状态还原 Codex 接管和原供应商。仅当路由之前关闭且没有其他应用依赖时关闭总开关。

官方说明 https://github.com/farion1231/cc-switch/blob/main/docs/guides/deeplink-site-integration-guide-zh.md
路由说明 https://github.com/farion1231/cc-switch/blob/main/docs/guides/codex-deepseek-routing-guide-zh.md （仅参考路由开关，不套用示例供应商）

## 仅有 Magpie 时

1. 向导选择 Magpie，点击「导入到 Magpie」。核对网站地址、Responses、对话供应商和模型，确认添加。
2. 在 Agents 页面选择 Codex，选刚添加的供应商和向导推荐模型，应用后复查。保持 Magpie 运行，重启 Codex。此路径使用 Magpie 转发，不同时启动 CC Switch 接管。
3. 恢复时在 Agents 里选回原模型或使用应用自带恢复操作。

官方说明 https://usemagpie.ai/docs/import 和 https://usemagpie.ai/docs/start
