const financialDigits = '零壹贰叁肆伍陆柒捌玖'
const placeUnits = ['仟', '佰', '拾', '']
const groupUnits = ['亿', '万', '']

function formatGroup(group: string) {
  let words = ''
  let hasGap = false
  for (let i = 0; i < group.length; i++) {
    const digit = Number(group[i])
    if (!digit) {
      hasGap = !!words
      continue
    }
    words += (hasGap ? '零' : '') + financialDigits[digit] + placeUnits[i]
    hasGap = false
  }
  return words
}

// 只转换服务端确认的人民币金额字符串，不用浮点数重新计算票面金额。
export function formatRmbInWords(amount: string) {
  const match = /^([0-9]{1,12})(?:\.([0-9]{1,2}))?$/.exec(amount)
  if (!match) return ''
  const groups = match[1].padStart(12, '0')
  let yuan = ''
  let hasGap = false

  for (let i = 0; i < groupUnits.length; i++) {
    const group = groups.slice(i * 4, (i + 1) * 4)
    if (group === '0000') {
      hasGap = !!yuan
      continue
    }
    if (yuan && (hasGap || group[0] === '0')) yuan += '零'
    yuan += formatGroup(group) + groupUnits[i]
    hasGap = group.endsWith('0')
  }

  const [jiao, fen] = (match[2] ?? '').padEnd(2, '0').split('').map(Number)
  const fraction = (jiao ? financialDigits[jiao] + '角' : '') +
    (fen ? (!jiao ? '零' : '') + financialDigits[fen] + '分' : '')
  return '人民币' + (yuan || '零') + '元' + (fraction || '整')
}
