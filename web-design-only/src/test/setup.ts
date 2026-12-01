// What jsdom lacks that the components ask for, and a clean start for each test.
import { cleanup } from '@testing-library/react'
import { afterEach } from 'vitest'

import { setTransport, token, whenSignedOut } from '@/api/client'
import { resetDemo } from '@/api/mock/server'
import { browserStorage, usePreferences } from '@/lib/preferences'
import { toasts } from '@/lib/toast'
import data from '../../public/data.json'

window.matchMedia ??= (query: string) =>
  ({ matches: false, media: query, addEventListener: () => {}, removeEventListener: () => {} }) as unknown as MediaQueryList

window.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

Element.prototype.getAnimations ??= () => []

window.PointerEvent ??= class extends MouseEvent {} as typeof PointerEvent

// jsdom does not scroll.
Element.prototype.scrollIntoView ??= () => {}

resetDemo(data)

afterEach(() => {
  cleanup()
  // These live outside any one render.
  sessionStorage.clear()
  localStorage.clear()
  token.set(undefined)
  setTransport(undefined)
  whenSignedOut(() => {})
  resetDemo(data)
  usePreferences.setState({ items: {}, storage: browserStorage })
  toasts.close()
})
