const RECEIVABLE_SCALE = 100_000_000n
const MAX_RECEIVABLE_AMOUNT = 999_999_999_999n * RECEIVABLE_SCALE
const WHOLE_FORMAT = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })

export function receivableUnits(value: string | null | undefined): bigint | null {
  const match = /^(-?)(\d{1,24})(?:\.(\d{1,8}))?$/.exec(value?.trim() ?? '')
  if (!match) return null
  const [, sign, whole, fraction = ''] = match
  const units = BigInt(whole) * RECEIVABLE_SCALE + BigInt(fraction.padEnd(8, '0'))
  return sign ? -units : units
}

export function validReceivableAmount(value: bigint | null): value is bigint {
  return value !== null && value > 0n && value <= MAX_RECEIVABLE_AMOUNT
}

function amountText(units: bigint, grouped: boolean) {
  const abs = units < 0n ? -units : units
  const whole = abs / RECEIVABLE_SCALE
  const fraction = (abs % RECEIVABLE_SCALE).toString().padStart(8, '0').replace(/0+$/, '')
  const number = grouped ? WHOLE_FORMAT.format(whole) : whole.toString()
  return (grouped ? `${units < 0n ? '−' : ''}$` : units < 0n ? '-' : '') + number +
    (grouped ? `.${fraction.padEnd(2, '0')}` : fraction ? `.${fraction}` : '')
}

export function receivableMoney(value: string | bigint | null | undefined) {
  const units = typeof value === 'bigint' ? value : receivableUnits(value)
  return units === null ? '—' : amountText(units, true)
}

export function receivableAmountInput(units: bigint) {
  return amountText(units, false)
}
