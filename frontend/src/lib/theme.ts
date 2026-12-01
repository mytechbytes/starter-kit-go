// Light, dark, or whatever the device says. The choice belongs to this browser; public/theme.js applies it before the
// first paint, and useTheme keeps it from then on.
import { useCallback, useEffect } from 'react'

import { usePreferences } from '@/lib/preferences'

export type ThemeChoice = 'light' | 'dark' | 'system'

const read = (saved: unknown): ThemeChoice => (saved === 'light' || saved === 'dark' ? saved : 'system')

export function useThemeChoice() {
  const choice = usePreferences((state) => read(state.items.theme))
  const set = usePreferences((state) => state.set)
  return [choice, useCallback((next: ThemeChoice) => set('theme', next), [set])] as const
}

/** Puts the page in the chosen theme, and keeps up with the device while the choice is "system". Used once. */
export function useTheme() {
  const [choice] = useThemeChoice()
  useEffect(() => {
    const device = window.matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      document.documentElement.dataset.theme = choice === 'system' ? (device.matches ? 'dark' : 'light') : choice
    }
    apply()
    device.addEventListener('change', apply)
    return () => device.removeEventListener('change', apply)
  }, [choice])
}
