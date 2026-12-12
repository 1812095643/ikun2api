import type { CcSwitchApiFormat, CcSwitchClientType } from '@/utils/ccswitchImport'
import type { KeyManualClient } from '@/utils/keyManualClients'

export type KeyGuideMethod = 'manual' | 'ccswitch' | 'magpie'

export interface KeyAgentGuide {
  id: string
  name: string
  category: 'cli' | 'editor' | 'desktop' | 'mobile'
  description: string
  docs: string
  manualClient?: KeyManualClient
  importClient?: CcSwitchClientType
  magpieAgent?: string
  location?: string
  formats?: CcSwitchApiFormat[]
  steps?: string[]
  tips?: string[]
}

export function getKeyAgentGuides(locale: string): KeyAgentGuide[] {
  const l = (zh: string, en: string) => locale.startsWith('zh') ? zh : en
  const chatFormats: CcSwitchApiFormat[] = ['openai_chat', 'anthropic', 'gemini_native']
  const mobileSteps = [
    l('安装原生客户端，打开设置中的模型服务商，新增自定义服务商。', 'Install the native app. Open model providers in Settings and add a custom provider.'),
    l('选择下方接口格式，逐项复制地址和密钥，刷新模型列表或填写此分组可用的完整模型 ID。', 'Select a protocol below, copy the URL and key, then refresh models or enter a full model ID supported by this key.'),
    l('保存并启用服务商，在新对话中选中该服务商和模型，发送一条短消息，再到本站使用记录查看结果。', 'Save and enable the provider. Select it and a model in a new conversation, send a short message, and check your gateway usage log.'),
  ]
  return [
    {
      id: 'claude-code', name: 'Claude Code', category: 'cli', manualClient: 'claude', importClient: 'claude', magpieAgent: 'Claude Code',
      description: l('按终端类型配置环境变量，或合并用户级 settings.json。', 'Configure your shell or merge the user-level settings.json.'),
      docs: 'https://docs.anthropic.com/en/docs/claude-code',
    },
    {
      id: 'codex', name: 'Codex CLI', category: 'cli', manualClient: 'codex', importClient: 'codex', magpieAgent: 'Codex CLI',
      description: l('配置用户目录中的 config.toml 和认证信息，模型目录按当前密钥获取。', 'Configure config.toml and authentication in your user directory. Load models available to this key.'),
      docs: 'https://developers.openai.com/codex/',
    },
    {
      id: 'codex-ws', name: 'Codex CLI (WebSocket)', category: 'cli', manualClient: 'codex-ws',
      description: l('使用 WebSocket 配置接入 Codex。', 'Connect Codex using the WebSocket configuration.'),
      docs: 'https://developers.openai.com/codex/',
    },
    {
      id: 'systemone', name: 'System One', category: 'cli', manualClient: 'systemone',
      description: l('通过 TypeSafe 原生接口调用 Jev。', 'Call Jev through the native TypeSafe endpoint.'),
      docs: '',
    },
    {
      id: 'gemini-cli', name: 'Gemini CLI', category: 'cli', manualClient: 'gemini', importClient: 'gemini', magpieAgent: 'Gemini CLI',
      description: l('使用 Gemini 原生接口，按下方配置选择对应系统。', 'Use the native Gemini protocol and the configuration for your operating system.'),
      docs: 'https://github.com/google-gemini/gemini-cli',
    },
    {
      id: 'grok-build', name: 'Grok Build', category: 'cli', manualClient: 'grok', importClient: 'grokbuild', magpieAgent: 'Grok Build',
      description: l('配置终端环境和 Grok 模型目录，保存后重开终端。', 'Configure your shell and Grok model directory, then reopen the terminal.'),
      docs: 'https://docs.x.ai/',
    },
    {
      id: 'opencode', name: 'OpenCode', category: 'cli', manualClient: 'opencode', importClient: 'opencode', magpieAgent: 'OpenCode',
      description: l('把下方供应商配置合并进 opencode.json，保留原有项目设置。', 'Merge the provider configuration into opencode.json while retaining your project settings.'),
      docs: 'https://opencode.ai/docs/',
    },
    {
      id: 'claude-vscode', name: 'Claude Code · VS Code', category: 'editor', manualClient: 'claude', importClient: 'claude', magpieAgent: 'Claude Code',
      description: l('安装 Claude Code 官方扩展，配置下方用户级 settings.json 后重新加载 VS Code 窗口。在扩展中选择自定义提供商。', 'Install the official Claude Code extension, apply the user-level settings.json below, and reload VS Code. Select the custom provider in the extension.'),
      docs: 'https://docs.anthropic.com/en/docs/claude-code',
    },
    {
      id: 'codex-vscode', name: 'Codex · VS Code', category: 'editor', manualClient: 'codex', importClient: 'codex', magpieAgent: 'Codex CLI',
      description: l('安装 Codex 官方扩展，使用下方同一份用户级配置。保存后重新加载 VS Code，并在扩展中选中对应模型。', 'Install the official Codex extension and use the same user-level configuration below. Reload VS Code and choose the configured model.'),
      docs: 'https://developers.openai.com/codex/',
    },
    {
      id: 'cursor', name: 'Cursor', category: 'editor', formats: ['openai_chat'],
      description: l('在编辑器的模型设置中连接本站。', 'Connect the gateway in your editor model settings.'),
      docs: 'https://docs.cursor.com/', location: 'Cursor Settings → Models',
      steps: [
        l('打开 Cursor Settings → Models，填入 OpenAI API Key，并启用 Override OpenAI Base URL。', 'Open Cursor Settings → Models, enter your OpenAI API Key, and enable Override OpenAI Base URL.'),
        l('复制下方带 /v1 的地址。在模型列表添加并勾选本站返回的完整模型 ID。', 'Copy the /v1 URL below. Add and enable a full model ID returned by this gateway.'),
        l('点击 Verify 后，在聊天界面选择刚添加的模型发送消息。', 'Click Verify, select the model in Chat, and send a message.'),
      ],
      tips: [l('自定义密钥的可用范围由 Cursor 当前版本决定。Tab 自动补全等功能还受客户端自身套餐约束。', 'The current Cursor version determines where custom keys can be used. Features such as Tab completion remain subject to the client plan.')],
    },
    ...['Cline', 'Roo Code'].map(name => ({
      id: name === 'Cline' ? 'cline' : 'roo-code', name, category: 'editor' as const,
      magpieAgent: name === 'Cline' ? 'Cline' : undefined,
      formats: ['openai_chat', 'anthropic'] as CcSwitchApiFormat[],
      description: l('在扩展中新增自定义模型提供商，逐项填写下方配置。', 'Add a custom provider in the extension using the fields below.'),
      docs: name === 'Cline' ? 'https://docs.cline.bot/' : 'https://docs.roocode.com/',
      location: name + ' → Settings → API Provider',
      steps: [
        l('安装并打开扩展，点击设置齿轮，按下方接口格式选择 API Provider。', 'Install and open the extension. Click Settings and select the matching API Provider.'),
        l('OpenAI Compatible 使用带 /v1 的地址。Anthropic 需要开启自定义 Base URL 并填写下方地址。', 'Use the /v1 URL for OpenAI Compatible. Enable a custom Base URL for Anthropic and enter the URL below.'),
        l('填写密钥和模型 ID，保存设置后发起一个小任务，再查看本站使用记录。', 'Enter the key and model ID, save, then run a small task and inspect your gateway usage log.'),
      ],
    })),
    {
      id: 'claude-desktop', name: 'Claude Desktop', category: 'desktop', importClient: 'claude-desktop', magpieAgent: 'Claude Desktop',
      description: l('通过 CC Switch 的 Claude Desktop 配置页导入并切换供应商。', 'Import and switch providers through the Claude Desktop page in CC Switch.'),
      docs: 'https://claude.ai/download',
      steps: [
        l('安装 Claude Desktop 和 CC Switch，在 CC Switch「应用」中启用 Claude Desktop。', 'Install Claude Desktop and CC Switch, then enable Claude Desktop under Apps in CC Switch.'),
        l('点下方「前往一键导入」，导入后按 CC Switch 的 Claude Desktop 指引从 Claude Code 同步供应商并切换。', 'Open one-click import below. Then follow the CC Switch Claude Desktop instructions to sync the provider from Claude Code and switch it on.'),
        l('完全退出并重新打开 Claude Desktop，在需要的 Code / Cowork 模式中发送一个小任务验证。', 'Quit and reopen Claude Desktop. Verify with a small task in the desired Code or Cowork mode.'),
      ],
    },
    {
      id: 'openclaw', name: 'OpenClaw', category: 'desktop', importClient: 'openclaw', magpieAgent: 'OpenClaw',
      description: l('由 CC Switch 写入当前密钥和模型的供应商配置。', 'Use CC Switch to configure a provider with this key and model.'),
      docs: 'https://github.com/openclaw/openclaw',
      steps: [
        l('按官方指引安装 OpenClaw，并在 CC Switch「应用」中启用 OpenClaw。', 'Install OpenClaw using its official guide and enable it in CC Switch → Apps.'),
        l('点下方「前往一键导入」，选择可用模型，导入后在 CC Switch 中启用该供应商。', 'Open one-click import below, select an available model, import, and activate the provider in CC Switch.'),
        l('重启 OpenClaw gateway 进程，让它重新读取配置，然后发送一条消息验证。', 'Restart the OpenClaw gateway to reload its configuration, then send a message to verify.'),
      ],
    },
    ...[
      { id: 'hermes', name: 'Hermes', client: 'hermes' as const, magpieAgent: 'Hermes Agent' },
      { id: 'pi', name: 'Pi', client: 'pi' as const, magpieAgent: 'Pi' },
      { id: 'antigravity', name: 'Antigravity CLI', client: 'agy' as const, magpieAgent: 'Antigravity CLI' },
    ].map(app => ({
      id: app.id, name: app.name, category: 'cli' as const, importClient: app.client, magpieAgent: app.magpieAgent,
      docs: 'https://github.com/farion1231/cc-switch',
      description: l('在 CC Switch 中安装应用并添加本站供应商。', 'Install the app and add this gateway as a provider in CC Switch.'),
      steps: [
        l('打开 CC Switch 左下角「应用」，安装目标应用并打开侧栏显示开关。', 'Open Apps in the lower-left of CC Switch, install the target app, and enable its sidebar entry.'),
        l('点下方「前往一键导入」，选择当前分组可用的接口格式和模型，确认导入。', 'Open one-click import below, choose a protocol and model available to this key, and confirm.'),
        l('回到 CC Switch 启用供应商，重开目标客户端，选中该供应商和模型后验证。', 'Activate the provider in CC Switch, reopen the client, select that provider and model, and verify.'),
      ],
    })),
    {
      id: 'ccswitch-apps', name: l('CC Switch 扩展应用', 'CC Switch apps'), category: 'desktop',
      description: l('Hermes、Pi、OMP、MCode、Kimi CLI、DSH 和 Antigravity 等应用，可在 CC Switch 的应用管理中安装并配置。', 'Apps such as Hermes, Pi, OMP, MCode, Kimi CLI, DSH, and Antigravity can be installed and configured in CC Switch.'),
      docs: 'https://github.com/farion1231/cc-switch', formats: ['openai_chat', 'anthropic', 'gemini_native'],
      location: 'CC Switch → Apps → Provider',
      steps: [
        l('打开 CC Switch「应用」，安装目标应用并启用它的侧栏入口。', 'Install the target app under CC Switch → Apps and enable its sidebar entry.'),
        l('在目标应用中新增自定义供应商，选择下方接口格式，填写地址、密钥和模型。若应用要求裸域名，以该应用的地址说明为准。', 'Add a custom provider for the target app and enter the protocol, URL, key, and model below. Follow the app-specific instructions when it expects a bare origin.'),
        l('保存并启用供应商，新开终端运行应用，在应用中确认使用的提供商和模型后发送消息。', 'Save and activate the provider, open a new terminal, run the app, and verify the selected provider and model with a message.'),
      ],
    },
    {
      id: 'chatbox', name: 'Chatbox', category: 'mobile', formats: chatFormats,
      description: l('手机原生客户端支持 OpenAI 兼容、Claude 和 Gemini 接口。', 'The native mobile app supports OpenAI-compatible, Claude, and Gemini protocols.'),
      docs: 'https://chatboxai.app', location: 'Chatbox → Settings → Model Provider', steps: mobileSteps,
      tips: [l('使用原生手机 App，并在设置中开启「改善网络兼容性」。Gemini Host 使用下方裸地址，客户端会自行补上 /v1beta。', 'Use the native app and enable Improve Network Compatibility. For Gemini Host, use the bare URL below. The client appends /v1beta.')],
    },
    {
      id: 'kelivo', name: 'Kelivo', category: 'mobile', formats: chatFormats,
      description: l('在模型服务商中新增自定义供应商。', 'Add a custom provider under model providers.'),
      docs: 'https://kelivo.psycheas.top/guide', location: 'Kelivo → Settings → Providers', steps: mobileSteps,
      tips: [l('Gemini 原生地址需要 /v1beta。保存后刷新模型列表，在对话页选择当前供应商的模型。', 'The native Gemini URL requires /v1beta. Refresh models after saving and choose a model from this provider in Chat.')],
    },
    {
      id: 'rikkahub', name: 'RikkaHub', category: 'mobile', formats: chatFormats,
      description: l('在供应商设置中连接本站，并为助手选择模型。', 'Connect this gateway under Providers and select a model for your assistant.'),
      docs: 'https://github.com/rikkahub/rikkahub', location: 'RikkaHub → Settings → Providers', steps: mobileSteps,
      tips: [l('Gemini 地址需要 /v1beta。编辑助手时也需要选中刚新增的供应商和模型。', 'Gemini requires /v1beta. Select the newly added provider and model when editing the assistant.')],
    },
    {
      id: 'cherry-studio-mobile', name: 'Cherry Studio Mobile', category: 'mobile', formats: chatFormats,
      description: l('在手机服务商设置中连接本站，保存后刷新模型。', 'Connect this gateway under mobile provider settings, save, and refresh models.'),
      docs: 'https://github.com/CherryHQ/cherry-studio', location: 'Cherry Studio → Settings → Providers', steps: mobileSteps,
      tips: [l('OpenAI 兼容地址使用 /v1，Gemini 原生使用 /v1beta。把模型添加到助手后再发起对话。', 'Use /v1 for OpenAI-compatible mode and /v1beta for native Gemini. Add the model to an assistant before starting a conversation.')],
    },
  ]
}
