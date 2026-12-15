export function formatPhone(raw: string) {
  const digits = raw.replace(/\D/g, '')
  const plus = raw.trim().startsWith('+')
  if (!digits) return plus ? '+' : ''
  if (plus && digits[0] !== '7') return `+${digits.slice(0, 15)}`
  const national = (plus || digits[0] === '7' || digits[0] === '8' ? digits.slice(1) : digits).slice(0, 10)
  let out = '+7'
  if (national) out += ` (${national.slice(0, 3)}`
  if (national.length > 3) out += `) ${national.slice(3, 6)}`
  if (national.length > 6) out += `-${national.slice(6, 8)}`
  if (national.length > 8) out += `-${national.slice(8)}`
  return out
}

export function isCompletePhone(value: string) {
  const digits = value.replace(/\D/g, '')
  return value.startsWith('+7') ? digits.length === 11 : digits.length >= 10
}

export function caretPosition(formatted: string, digitsAfter: number) {
  let pos = formatted.length
  for (let left = digitsAfter; left > 0 && pos > 0; pos--) if (/\d/.test(formatted[pos - 1])) left--
  return pos
}
