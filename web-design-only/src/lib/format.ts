/** A moment, as the reader's computer writes it. */
export const when = (iso: string | null | undefined) =>
  iso ? new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : '—'

/** The day of a moment, without the time. */
export const onDay = (iso: string) => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' })

/** A calendar date such as "2026-05-13" as "May 13, 2026". */
export const longDay = (date: string) =>
  new Date(`${date}T00:00:00Z`).toLocaleDateString('en-US', { month: 'short', day: '2-digit', year: 'numeric', timeZone: 'UTC' })
/** The day and the clock of a moment, apart. */
export const dayOf = (iso: string) => new Date(iso).toLocaleDateString('en-US', { month: 'short', day: '2-digit', year: 'numeric' })
export const timeOf = (iso: string) => new Date(iso).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' })

export const messageOf = (error: unknown) => (error instanceof Error ? error.message : 'Something went wrong.')

export const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

const whole = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })
const short = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })
const money = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 })

/** 245,320 */
export const number = (n: number) => whole.format(n)
/** 245.3K */
export const compact = (n: number) => short.format(n)
/** $482,450 */
export const currency = (n: number) => money.format(n)
/** $482.5K */
export const compactCurrency = (n: number) => `$${short.format(n)}`

/** "Sam Taylor" → "ST", for a picture that is not there. */
export const initials = (name: string) =>
  name.split(/\s+/).filter(Boolean).slice(0, 2).map((word) => word[0].toUpperCase()).join('')

/** A calendar date such as "2026-11-28" as "Nov 28". */
export const shortDay = (date: string) =>
  new Date(`${date}T00:00:00Z`).toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' })

const relative = new Intl.RelativeTimeFormat('en', { numeric: 'auto', style: 'short' })
/** "5 min. ago", "yesterday". */
export function ago(iso: string, now = Date.now()) {
  const seconds = Math.round((new Date(iso).getTime() - now) / 1000)
  if (seconds > -60) return 'just now'
  const [size, unit] = ([[86_400, 'day'], [3600, 'hour'], [60, 'minute']] as const).find(([s]) => Math.abs(seconds) >= s) ?? [1, 'second' as const]
  return relative.format(Math.round(seconds / size), unit)
}
