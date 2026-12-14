export const LOCALE = 'ru-RU'

let currency = 'USD'
let formatter = makeFormatter(currency, 2)
let wholeFormatter = makeFormatter(currency, 0)
let compactFormatter = makeFormatter(currency, 0, true)

function makeFormatter(code: string, digits: number, compact = false) {
  try {
    return new Intl.NumberFormat(LOCALE, {
      style: 'currency',
      currency: code,
      notation: compact ? 'compact' : 'standard',
      minimumFractionDigits: compact ? 0 : digits,
      maximumFractionDigits: compact ? 1 : digits,
    })
  } catch {
    return new Intl.NumberFormat(LOCALE, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  }
}

export function setCurrency(code: string) {
  if (code === currency) return
  currency = code
  formatter = makeFormatter(code, 2)
  wholeFormatter = makeFormatter(code, 0)
  compactFormatter = makeFormatter(code, 0, true)
}

export const getCurrency = () => currency

export const money = (cents: number) => formatter.format(cents / 100)

export const moneyShort = (cents: number) => {
  const v = cents / 100
  return Math.abs(v) >= 10_000 ? compactFormatter.format(v) : wholeFormatter.format(v)
}

export function parseMoney(input: string): number | null {
  let s = input.replace(/[^\d.,]/g, '')
  if (!/\d/.test(s)) return null
  const lastDot = s.lastIndexOf('.')
  const lastComma = s.lastIndexOf(',')
  const sep = Math.max(lastDot, lastComma)
  const decimals = sep >= 0 ? s.length - sep - 1 : 0
  const both = lastDot >= 0 && lastComma >= 0
  const repeated = sep >= 0 && s.split(s[sep]).length > 2
  if (sep >= 0 && (both || (!repeated && decimals <= 2))) {
    s = s.slice(0, sep).replace(/[.,]/g, '') + '.' + s.slice(sep + 1)
  } else {
    s = s.replace(/[.,]/g, '')
  }
  if (!/^\d+(\.\d{0,2})?$/.test(s)) return null
  const [whole, frac = ''] = s.split('.')
  const cents = Number(whole) * 100 + Number((frac + '00').slice(0, 2))
  return Number.isSafeInteger(cents) ? cents : null
}

export const centsToInput = (cents: number) => (cents ? (cents / 100).toFixed(2) : '')

export const pct = (part: number, whole: number) => (whole > 0 ? (part / whole) * 100 : 0)
export const pctLabel = (part: number, whole: number) => `${pct(part, whole).toFixed(1)}%`

export const todayISO = () => {
  const d = new Date()
  return toISO(d)
}

export const toISO = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

export const fromISO = (s: string) => {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, m - 1, d)
}

export const formatDate = (iso: string) =>
  fromISO(iso).toLocaleDateString(LOCALE, { day: 'numeric', month: 'short', year: 'numeric' }).replace(/\s?г\.$/, '')

export const formatDateShort = (iso: string) =>
  fromISO(iso).toLocaleDateString(LOCALE, { day: 'numeric', month: 'short' })

export const monthLabel = (iso: string) => {
  const s = fromISO(iso).toLocaleDateString(LOCALE, { month: 'long', year: 'numeric' }).replace(/\s?г\.$/, '')
  return s.charAt(0).toUpperCase() + s.slice(1)
}

export function plural(n: number, one: string, few: string, many: string) {
  const m10 = n % 10
  const m100 = n % 100
  if (m10 === 1 && m100 !== 11) return one
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few
  return many
}
