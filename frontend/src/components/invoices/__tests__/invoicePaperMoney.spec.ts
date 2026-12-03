import { describe, expect, it } from 'vitest'
import { formatRmbInWords } from '../invoicePaperMoney'

describe('人民币票面大写', () => {
  it.each([
    ['680.00', '人民币陆佰捌拾元整'],
    ['1409.50', '人民币壹仟肆佰零玖元伍角'],
    ['6007.14', '人民币陆仟零柒元壹角肆分'],
    ['100000010.03', '人民币壹亿零壹拾元零叁分'],
    ['10001000.00', '人民币壹仟万零壹仟元整'],
    ['0.01', '人民币零元零壹分'],
    ['0', '人民币零元整'],
  ])('保留 %s 的整数与分角', (amount, expected) => {
    expect(formatRmbInWords(amount)).toBe(expected)
  })

  it('不会对格式异常或超出精度的金额生成大写', () => {
    for (const amount of ['-12.00', '1e5', '12.001', '1,200.20', '1000000000000.00']) {
      expect(formatRmbInWords(amount)).toBe('')
    }
  })
})
