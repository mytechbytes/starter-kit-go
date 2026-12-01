// The live connection that says there is news: it is closed while nobody looks, and comes back after being refused.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { listen, setListener } from '@/api/stream'

class FakeSource {
  static CLOSED = 2
  static made: FakeSource[] = []
  readyState = 1
  closed = false
  onerror: () => void = () => {}
  private heard: Record<string, () => void> = {}
  constructor(readonly url: string) {
    FakeSource.made.push(this)
  }
  addEventListener(name: string, then: () => void) {
    this.heard[name] = then
  }
  close() {
    this.closed = true
  }
  say(name: string) {
    this.heard[name]()
  }
  refuse() {
    this.readyState = FakeSource.CLOSED
    this.onerror()
  }
}

const open = () => FakeSource.made.filter((s) => !s.closed)
const look = (state: 'visible' | 'hidden') => {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange'))
}

describe('hearing of news', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal('EventSource', FakeSource)
    FakeSource.made = []
    setListener() // over the network, as the application does
    look('visible')
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('asks again on connecting and on each change, until stopped', () => {
    const changed = vi.fn()
    const stop = listen(changed)
    expect(open().map((s) => s.url)).toEqual(['/api/v1/notifications/stream'])
    open()[0].say('ready')
    open()[0].say('changed')
    expect(changed).toHaveBeenCalledTimes(2)
    stop()
    expect(open()).toHaveLength(0)
    look('hidden')
    look('visible')
    expect(open()).toHaveLength(0)
  })

  it('holds no connection while the tab is not seen', () => {
    const stop = listen(() => {})
    look('hidden')
    expect(open()).toHaveLength(0)
    look('visible')
    expect(open()).toHaveLength(1)
    stop()
  })

  it('leaves a lost connection to the browser, and reopens a refused one, waiting longer each time', () => {
    const changed = vi.fn()
    const stop = listen(changed)
    open()[0].onerror() // lost: the browser is trying again by itself
    expect(open()).toHaveLength(1)
    for (const wait of [2_000, 4_000, 8_000]) {
      open()[0].refuse()
      vi.advanceTimersByTime(wait - 1)
      expect(open()).toHaveLength(0)
      vi.advanceTimersByTime(1)
      expect(open()).toHaveLength(1)
    }
    expect(changed).toHaveBeenCalledTimes(3) // asking renews a sign-in that ran out
    // Once connected, the waits start short again.
    open()[0].say('ready')
    open()[0].refuse()
    vi.advanceTimersByTime(2_000)
    expect(open()).toHaveLength(1)
    stop()
  })

  it('does without where the browser has no such connection', () => {
    vi.stubGlobal('EventSource', undefined)
    expect(() => listen(() => {})()).not.toThrow()
  })
})
