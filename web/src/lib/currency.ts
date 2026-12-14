import { LOCALE } from './format'

export const POPULAR_CURRENCIES = ['RUB', 'USD', 'EUR', 'KZT', 'BYN', 'UAH', 'UZS', 'KGS', 'AMD', 'GEL', 'AZN', 'TRY', 'AED', 'CNY', 'GBP', 'THB']

const FALLBACK = [...POPULAR_CURRENCIES, 'JPY', 'CHF', 'CAD', 'AUD', 'PLN', 'CZK', 'SEK', 'NOK', 'DKK', 'INR', 'BRL', 'MXN', 'ILS', 'KRW', 'HKD', 'SGD']

export function allCurrencies(): string[] {
  try {
    return Intl.supportedValuesOf('currency')
  } catch {
    return FALLBACK.toSorted()
  }
}

let names: Intl.DisplayNames | null = null

export function currencyName(code: string): string {
  try {
    names ??= new Intl.DisplayNames([LOCALE], { type: 'currency' })
    const name = names.of(code)
    return name && name !== code ? name[0].toUpperCase() + name.slice(1) : code
  } catch {
    return code
  }
}

export function currencySample(code: string): string {
  try {
    return new Intl.NumberFormat(LOCALE, { style: 'currency', currency: code }).format(1234.56)
  } catch {
    return `1 234,56 ${code}`
  }
}

export const isCurrencyCode = (v: string) => /^[A-Z]{3}$/.test(v)
