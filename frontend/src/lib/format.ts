import { locale, tr } from '@/lib/i18n'

// Moments are shown in the time zone of whoever is signed in. Calendar dates, such as an invoice's, have none and are
// shown as they are.
let zone: string | undefined

/** Shows moments in this time zone from now on; without one, or with one the browser does not know, in the computer's. */
export function showTimesIn(timeZone?: string) {
  try {
    zone = timeZone && new Intl.DateTimeFormat('en-US', { timeZone }).resolvedOptions().timeZone
  } catch {
    zone = undefined
  }
}

/** A moment, as the reader's computer writes it. */
export const when = (iso: string | null | undefined) =>
  iso ? new Date(iso).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short', timeZone: zone }) : '—'

/** The day of a moment, without the time. */
export const onDay = (iso: string) => new Date(iso).toLocaleDateString(locale(), { dateStyle: 'medium', timeZone: zone })

/** A moment as a "datetime-local" input holds it: the time on this device. */
export function toInput(iso: string | null | undefined) {
  if (!iso) return ''
  const at = new Date(iso)
  return new Date(at.getTime() - at.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}
/** What a "datetime-local" input holds, as the server takes it; nothing for an empty one. */
export const fromInput = (value: string) => (value ? new Date(value).toISOString() : null)

/** Today's calendar date where the reader is, such as "2026-11-28". */
export const today = (now = new Date()) => now.toLocaleDateString('en-CA', { timeZone: zone })

/** A calendar date such as "2026-05-13" as "May 13, 2026". */
export const longDay = (date: string) =>
  new Date(`${date}T00:00:00Z`).toLocaleDateString(locale(), { month: 'short', day: '2-digit', year: 'numeric', timeZone: 'UTC' })
/** The day and the clock of a moment, apart. */
export const dayOf = (iso: string) => new Date(iso).toLocaleDateString(locale(), { month: 'short', day: '2-digit', year: 'numeric', timeZone: zone })
export const timeOf = (iso: string) => new Date(iso).toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit', timeZone: zone })

export const messageOf = (error: unknown) => tr(error instanceof Error ? error.message : 'Something went wrong.')

export const count = (n: number, one: string, many = `${one}s`) => `${n} ${tr(n === 1 ? one : many)}`

/** 245,320 */
export const number = (n: number) => new Intl.NumberFormat(locale(), { maximumFractionDigits: 0 }).format(n)
/** 245.3K */
export const compact = (n: number) => new Intl.NumberFormat(locale(), { notation: 'compact', maximumFractionDigits: 1 }).format(n)

/** "Sam Taylor" → "ST", for a picture that is not there. */
export const initials = (name: string) =>
  name.split(/\s+/).filter(Boolean).slice(0, 2).map((word) => word[0].toUpperCase()).join('')

/** A calendar date such as "2026-11-28" as "Nov 28". */
export const shortDay = (date: string) =>
  new Date(`${date}T00:00:00Z`).toLocaleDateString(locale(), { month: 'short', day: 'numeric', timeZone: 'UTC' })

/** "5 min. ago", "yesterday". */
export function ago(iso: string, now = Date.now()) {
  const seconds = Math.round((new Date(iso).getTime() - now) / 1000)
  if (seconds > -60) return tr('just now')
  const [size, unit] = ([[86_400, 'day'], [3600, 'hour'], [60, 'minute']] as const).find(([s]) => Math.abs(seconds) >= s) ?? [1, 'second' as const]
  return new Intl.RelativeTimeFormat(locale(), { numeric: 'auto', style: 'short' }).format(Math.round(seconds / size), unit)
}
