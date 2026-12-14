import { describe, expect, it } from 'vitest'
import { money, parseMoney, plural, setCurrency } from './format'

describe('parseMoney', () => {
  it.each([
    ['1200', 120000],
    ['1 200,50', 120050],
    ['1200.5', 120050],
    ['1,200.50', 120050],
    ['1.200,50', 120050],
    ['1.200.000', 120000000],
    ['1,200', 120000],
    ['500 ₸', 50000],
    ['₽ 99,9', 9990],
    ['0,07', 7],
  ])('%s → %d', (input, cents) => {
    expect(parseMoney(input)).toBe(cents)
  })

  it.each(['', 'abc', '1.2.3,456', '12.345,678'])('rejects %s', (input) => {
    expect(parseMoney(input)).toBeNull()
  })
})

describe('money', () => {
  it('formats in the chosen currency', () => {
    setCurrency('RUB')
    expect(money(123456)).toMatch(/1\s234,56\s₽/)
    setCurrency('USD')
    expect(money(100)).toContain('$')
  })

  it('falls back to a plain number for unknown codes', () => {
    setCurrency('ZZZ')
    expect(money(150)).toMatch(/1,50/)
  })
})

describe('plural', () => {
  it.each([
    [1, 'день'],
    [3, 'дня'],
    [5, 'дней'],
    [11, 'дней'],
    [21, 'день'],
    [104, 'дня'],
  ])('%d %s', (n, word) => {
    expect(plural(n, 'день', 'дня', 'дней')).toBe(word)
  })
})
