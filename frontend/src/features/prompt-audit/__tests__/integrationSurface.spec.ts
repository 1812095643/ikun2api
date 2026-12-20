import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path: string) => readFileSync(resolve(here, path), 'utf8')

describe('Prompt Audit integration surface', () => {
  it('registers an admin-only unified route and keeps old audit links', () => {
    const router = read('../../../router/index.ts')
    const route = router.slice(router.indexOf("path: '/admin/security-audit'"), router.indexOf("path: '/admin/risk-control'"))
    expect(route).toContain('requiresAuth: true')
    expect(route).toContain('requiresAdmin: true')
    expect(route).toContain('SecurityAuditView.vue')
    for (const [path, tab] of [['risk-control', 'moderation'], ['prompt-audit', 'prompt'], ['user-request-audit', 'requests']]) {
      expect(router.slice(router.indexOf("path: '/admin/" + path + "'")).split('\n  },', 1)[0]).toContain("tab: '" + tab + "'")
    }
  })

  it('uses one sidebar entry instead of repeating the three history views', () => {
    const sidebar = read('../../../components/layout/AppSidebar.vue')
    expect(sidebar).toContain("path: '/admin/security-audit'")
    expect(sidebar).not.toContain("path: '/admin/risk-control'")
    expect(sidebar).not.toContain("path: '/admin/prompt-audit'")
    expect(sidebar).not.toContain("path: '/admin/user-request-audit'")
  })

  it('keeps Prompt Audit locale trees symmetric and all operational controls named', () => {
    expect(Object.keys(zh.admin.promptAudit)).toEqual(Object.keys(en.admin.promptAudit))
    expect(zh.nav.securityAudit).toBeTruthy()
    expect(en.nav.securityAudit).toBeTruthy()
    const endpoint = read('../components/EndpointPool.vue')
    const events = read('../components/EventWorkspace.vue')
    expect(endpoint).toContain('aria-label')
    expect(events).toContain('aria-label')
    expect(events).toContain('DataTable')
    expect(events).toContain('aria-expanded')
  })
})
