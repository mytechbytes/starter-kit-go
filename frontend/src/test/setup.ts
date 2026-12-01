// What jsdom lacks that the components ask for, and a clean start for each test.
import { cleanup, configure } from '@testing-library/react'
import { afterEach, beforeEach } from 'vitest'

import { setTransport, whenSignedOut, whenViewEnded } from '@/api/client'
import { setListener } from '@/api/stream'
import { browserStorage, usePreferences } from '@/lib/preferences'
import { toasts } from '@/lib/toast'
import { forgetFaults } from '@/lib/faults'
import { fakeListen, fakeServer, resetFake } from './fake-api/server'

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

// Screens are drawn far more slowly while coverage is measured, and on a shared runner: what is waited for is given
// time. A test that passes does not wait any longer for it.
configure({ asyncUtilTimeout: 5000 })

beforeEach(() => {
  resetFake()
  forgetFaults()
  setTransport(fakeServer)
  setListener(fakeListen)
})

afterEach(() => {
  cleanup()
  // These live outside any one render.
  sessionStorage.clear()
  localStorage.clear()
  setTransport(undefined)
  setListener(undefined)
  whenSignedOut(() => {})
  whenViewEnded(() => {})
  usePreferences.setState({ items: {}, storage: browserStorage })
  toasts.close()
})
