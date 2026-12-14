import { describe, expect, it } from 'vitest'
import { allCurrencies, currencyName, currencySample, isCurrencyCode } from './currency'

describe('currency helpers', () => {
  it('lists ISO currencies including the popular ones', () => {
    const all = allCurrencies()
    for (const code of ['RUB', 'USD', 'EUR', 'KZT']) expect(all).toContain(code)
  })

  it('names currencies in Russian', () => {
    expect(currencyName('RUB')).toMatch(/^Российский рубль$/i)
    expect(currencyName('QQQ')).toBe('QQQ')
  })

  it('shows a formatted sample', () => {
    expect(currencySample('EUR')).toContain('€')
    expect(currencySample('QQQ')).toContain('QQQ')
  })

  it('validates codes', () => {
    expect(isCurrencyCode('USD')).toBe(true)
    expect(isCurrencyCode('usd')).toBe(false)
    expect(isCurrencyCode('USDT')).toBe(false)
  })
})
