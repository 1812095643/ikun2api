export interface RequestTimezoneSettings {
  timezoneMode: 'preserve' | 'omit' | 'override' | 'proxy'
  timezone: string
}


export function readClaudeRequestTimezone(extra?: Record<string, unknown> | null): RequestTimezoneSettings {
  const mode = extra?.claude_request_timezone_mode
  return {
    timezoneMode: mode === 'omit' || mode === 'override' || mode === 'proxy' ? mode : 'preserve',
    timezone: typeof extra?.claude_request_timezone === 'string' ? extra.claude_request_timezone : ''
  }
}

export function writeClaudeRequestTimezone(extra: Record<string, unknown>, value: RequestTimezoneSettings): void {
  extra.claude_request_timezone_mode = value.timezoneMode
  if (value.timezoneMode === 'override') extra.claude_request_timezone = value.timezone
  else delete extra.claude_request_timezone
}
