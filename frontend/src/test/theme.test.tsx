// Light, dark, or the device's choice.
import { act, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import script from '../../public/theme.js?raw'
import { click, open } from './render'

const shown = () => document.documentElement.dataset.theme
const saved = () => JSON.parse(localStorage.getItem('dashboard.preferences') ?? '{}') as { theme?: string }

/** A device whose own setting the test can change. */
function device(dark: boolean) {
  const listeners = new Set<() => void>()
  const media = {
    matches: dark,
    addEventListener: (_: string, listener: () => void) => listeners.add(listener),
    removeEventListener: (_: string, listener: () => void) => listeners.delete(listener),
  }
  const ordinary = window.matchMedia
  vi.spyOn(window, 'matchMedia').mockImplementation((query) =>
    query.includes('prefers-color-scheme') ? (media as unknown as MediaQueryList) : ordinary(query))
  return (next: boolean) => act(() => {
    media.matches = next
    listeners.forEach((listener) => listener())
  })
}

async function pick(choice: string) {
  click(screen.getByRole('button', { name: /^Theme:/ }))
  click(await screen.findByRole('menuitemradio', { name: choice }))
}

describe('the theme', () => {
  beforeEach(() => { delete document.documentElement.dataset.theme })
  afterEach(() => vi.restoreAllMocks())

  it('follows the device until one is chosen, and stays chosen', async () => {
    const turn = device(false)
    open('/profile')
    await screen.findByRole('button', { name: 'Theme: System' })
    expect(shown()).toBe('light')
    turn(true)
    expect(shown()).toBe('dark')

    await pick('Light')
    await screen.findByRole('button', { name: 'Theme: Light' })
    expect([shown(), saved().theme]).toEqual(['light', 'light'])
    turn(false)
    turn(true)
    expect(shown()).toBe('light')

    await pick('Dark')
    await waitFor(() => expect(shown()).toBe('dark'))
    await pick('System')
    turn(false)
    await waitFor(() => expect(shown()).toBe('light'))
  })

  it('can be chosen before signing in', async () => {
    device(false)
    open('/sign-in', null)
    await screen.findByRole('button', { name: 'Theme: System' })
    await pick('Dark')
    await waitFor(() => expect(shown()).toBe('dark'))
  })

  describe('before the first paint', () => {
    const run = () => (0, eval)(script)
    it.each([
      ['nothing saved, a dark device', null, true, 'dark'],
      ['nothing saved, a light device', null, false, 'light'],
      ['light chosen on a dark device', '{"theme":"light"}', true, 'light'],
      ['dark chosen on a light device', '{"theme":"dark"}', false, 'dark'],
      ['system chosen', '{"theme":"system"}', true, 'dark'],
      ['something else saved', 'not json', false, 'light'],
    ])('%s', (_, stored, dark, expected) => {
      device(dark)
      if (stored) localStorage.setItem('dashboard.preferences', stored)
      run()
      expect(shown()).toBe(expected)
    })
  })
})
