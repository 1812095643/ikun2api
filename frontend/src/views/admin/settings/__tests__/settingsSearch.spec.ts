import { describe, expect, it } from 'vitest'
import { pinyin } from 'pinyin-pro'
import { addPinyinSearchText, normalizeSettingsSearchText, rankSettingsSearch, readSettingsSectionFields } from '../settingsSearch'

const s3 = { section: 'backup-s3', path: '备份与恢复 › S3 存储配置' }
const accessKey = { ...s3, label: 'Access Key ID', field: 'backup-s3-access-key' }
const template = { section: 'codex', path: '网关设置 › Codex 设置', label: 'Codex 打票与降智检测模板', field: 'codex-probe-template' }

describe('settings search', () => {
  it('normalizes case, spacing, and punctuation for field content search', () => {
    const documents = [{ ...s3, label: 'Secret Access Key' }, accessKey]
    expect(rankSettingsSearch(documents, 'access')[0]).toBe(accessKey)
    expect(rankSettingsSearch(documents, 'S3 access key')[0]).toBe(accessKey)
    expect(rankSettingsSearch(documents, 'smtp access')).toEqual([])
    expect(normalizeSettingsSearchText('ＡＣＣＥＳＳ-Key')).toBe('access key')
  })

  it('matches Chinese field labels by full pinyin and initials', () => {
    const transliterate = (text: string) => addPinyinSearchText(text, value => pinyin(value, { toneType: 'none' }))
    for (const query of ['打票', 'dapiao', 'dǎ piào', 'dp', 'codex dapiao']) {
      expect(rankSettingsSearch([template], query, transliterate)[0]).toBe(template)
    }
  })

  it('searches help text and links to its field without indexing the entered value', () => {
    const section = document.createElement('section')
    section.innerHTML = '<div><label for="test-retain-days">最大天数</label><input id="test-retain-days" value="private-value"><p>自动删除旧备份</p></div>'
    document.body.append(section)
    try {
      const fields = readSettingsSectionFields(section, 'backup-schedule', '备份与恢复')
      expect(rankSettingsSearch(fields, '自动删除')[0]?.field).toBe('test-retain-days')
      expect(rankSettingsSearch(fields, 'private-value')).toEqual([])
    } finally {
      section.remove()
    }
  })
})
