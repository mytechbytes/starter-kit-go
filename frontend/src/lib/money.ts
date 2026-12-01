// Money is a whole number of a currency's smallest unit, such as cents, beside the currency's code. It is read and
// written here without ever becoming a fraction, which could lose one.

/** Currencies whose smallest unit is not a hundredth. The server keeps its own list, in billing's code. */
import { tr } from '@/lib/i18n'

const places: Record<string, number> = { BHD: 3, JPY: 0, KRW: 0, KWD: 3 }

export const decimalsOf = (currency: string) => places[currency] ?? 2

/** An amount as an input holds it: 123450 in USD is "1234.50". */
export function plainAmount(minor: number, currency: string) {
  const decimals = decimalsOf(currency)
  const digits = String(Math.abs(minor)).padStart(decimals + 1, '0')
  const cut = digits.length - decimals
  return `${minor < 0 ? '-' : ''}${digits.slice(0, cut)}${decimals ? `.${digits.slice(cut)}` : ''}`
}

/** "USD 1,234.50", as invoices write it. The code, not a symbol, so that nobody has to guess whose dollar is meant. */
export function money(minor: number, currency: string) {
  const [whole, part] = plainAmount(minor, currency).split('.')
  return `${currency} ${whole.replace(/\B(?=(\d{3})+$)/g, ',')}${part === undefined ? '' : `.${part}`}`
}

/** The largest amount the server bills, in smallest units. */
const most = 1_000_000_000_000

/** What someone typed, in smallest units. Null if it is not an amount of this currency. Commas and spaces are allowed. */
export function amountOf(text: string, currency: string): number | null {
  const decimals = decimalsOf(currency)
  const found = /^(\d+)(?:\.(\d*))?$/.exec(text.replace(/[\s,]/g, ''))
  if (!found) return null
  const [, whole, part = ''] = found
  if (part.length > decimals) return null
  const minor = Number(whole + part.padEnd(decimals, '0'))
  return minor <= most ? minor : null
}

/** What is said when an amount cannot be read. */
export const amountHint = (currency: string) => {
  const decimals = decimalsOf(currency)
  return decimals ? tr('Enter an amount with at most {decimals} decimal places.', { decimals }) : tr('Enter a whole amount: {currency} has no smaller unit.', { currency })
}

/** A rate in hundredths of a percent as people write it: 1850 is "18.5". */
export const percentOf = (bps: number) => plainAmount(bps, 'USD').replace(/\.?0+$/, '') || '0'

/** "18.5" in hundredths of a percent; null if it is not a rate from 0 to 100. */
export function rateOf(text: string): number | null {
  const bps = amountOf(text, 'USD')
  return bps !== null && bps <= 10_000 ? bps : null
}
