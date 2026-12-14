import type { GroupPlatform } from '@/types'

export type KeyManualClient = 'claude' | 'codex' | 'codex-ws' | 'gemini' | 'grok' | 'opencode' | 'systemone'

export function getKeyManualClients(
  platform: GroupPlatform | null,
  claudeCodeOnly?: boolean,
  allowMessagesDispatch?: boolean,
): KeyManualClient[] {
  if (!platform) return []
  if (claudeCodeOnly) return ['claude']
  switch (platform) {
    case 'typesafe': return ['systemone']
    case 'openai_bps': return ['codex']
    case 'qwen': return ['codex', 'claude', 'opencode']
    case 'openai': return allowMessagesDispatch ? ['codex', 'codex-ws', 'claude', 'opencode'] : ['codex', 'codex-ws', 'opencode']
    case 'gemini': return ['gemini', 'codex', 'opencode']
    case 'antigravity': return ['claude', 'gemini', 'codex', 'opencode']
    case 'grok': return ['grok', 'claude', 'codex', 'opencode']
    default: return ['claude', 'codex', 'opencode']
  }
}
