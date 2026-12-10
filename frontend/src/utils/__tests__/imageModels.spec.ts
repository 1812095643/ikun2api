import { describe, expect, it } from 'vitest'
import { isGeminiImageGenerationModel } from '../imageModels'

describe('Gemini 生图模型识别', () => {
  it.each(['gemini-nano-banana-2.1', 'gemini-nano-banana-3', 'models/GEMINI-NANO-BANANA-3', 'gemini-3.1-flash-image'])('识别 %s', (model) => {
    expect(isGeminiImageGenerationModel(model)).toBe(true)
  })

  it.each(['gemini-nano-banana-', 'gemini-nano-banana-3-preview', 'gemini-nano-banana-2..1', 'custom-gemini-nano-banana-3', 'gemini-3.5-flash', undefined])('普通模型不进入生图测试：%s', (model) => {
    expect(isGeminiImageGenerationModel(model)).toBe(false)
  })
})
