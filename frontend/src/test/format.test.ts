// Dates are shown where the reader is.
import { afterEach, describe, expect, it } from 'vitest'

import { dayOf, longDay, onDay, shortDay, showTimesIn, timeOf, today, when } from '@/lib/format'

const evening = '2026-11-28T20:30:00Z'

describe('dates', () => {
  afterEach(() => showTimesIn())

  it('shows a moment in the person’s time zone', () => {
    showTimesIn('Asia/Kolkata')
    expect([dayOf(evening), timeOf(evening)]).toEqual(['Nov 29, 2026', '02:00 AM'])
    expect(onDay(evening)).toContain('29')
    expect(when(evening)).toContain('29')
    expect(today(new Date(evening))).toBe('2026-11-29')

    // Checked in two zones a day apart, so that the computer's own cannot pass for either.
    showTimesIn('America/Los_Angeles')
    expect([dayOf(evening), timeOf(evening)]).toEqual(['Nov 28, 2026', '12:30 PM'])
    expect(onDay(evening)).toContain('28')
    expect(when(evening)).toContain('28')
    expect(today(new Date(evening))).toBe('2026-11-28')
  })

  it('leaves a calendar date as it is, wherever it is read', () => {
    for (const zone of ['Pacific/Kiritimati', 'Pacific/Pago_Pago']) {
      showTimesIn(zone)
      expect([longDay('2026-11-28'), shortDay('2026-11-28')]).toEqual(['Nov 28, 2026', 'Nov 28'])
    }
  })

  it('falls back to the computer’s zone for one the browser does not know', () => {
    const own = dayOf(evening)
    showTimesIn('Nowhere/At_All')
    expect(dayOf(evening)).toBe(own)
  })
})
