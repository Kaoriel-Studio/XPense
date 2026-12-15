import { describe, expect, it } from 'vitest'
import { caretPosition, formatPhone, isCompletePhone } from './phone'

const typed = (keys: string) => [...keys].reduce((value, key) => formatPhone(value + key), '')

describe('formatPhone', () => {
  it('puts +7 in front however the number is started', () => {
    for (const keys of ['9991234567', '89991234567', '79991234567', '+79991234567']) expect(typed(keys)).toBe('+7 (999) 123-45-67')
  })

  it('formats pasted and stored numbers', () => {
    expect(formatPhone('8 (999) 123-45-67')).toBe('+7 (999) 123-45-67')
    expect(formatPhone('+79991234567')).toBe('+7 (999) 123-45-67')
  })

  it('leaves other country codes unmasked', () => {
    expect(typed('+14155550100')).toBe('+14155550100')
  })

  it('can be erased to empty with backspace', () => {
    let value = typed('9991234567')
    for (let i = 0; i < 30 && value; i++) value = formatPhone(value.slice(0, -1))
    expect(value).toBe('')
  })
})

describe('isCompletePhone', () => {
  it('wants all ten digits after +7', () => {
    expect(isCompletePhone('+7 (999) 123-45-6')).toBe(false)
    expect(isCompletePhone('+7 (999) 123-45-67')).toBe(true)
    expect(isCompletePhone('+14155550100')).toBe(true)
  })
})

describe('caretPosition', () => {
  it('keeps the same digits to the right of the caret', () => {
    expect(caretPosition('+7 (999) 123-45-67', 0)).toBe(18)
    expect(caretPosition('+7 (999) 123-45-67', 4)).toBe(13)
  })
})
