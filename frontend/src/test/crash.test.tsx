// A screen that cannot be drawn shows a way on, and the server is told.
import { render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { setTransport } from '@/api/client'
import { CrashBoundary, page } from '@/components/app/crash'
import { DataError } from '@/data/source'
import { faultsPerLoad, reportFault, watchFaults } from '@/lib/faults'

import { fakeServer, joining } from './fake-api/server'
import { click, open, press, where } from './render'

const broken = { with: undefined as Error | undefined }
vi.mock('@/features/roles/roles-page', () => ({
  default: () => {
    if (broken.with) throw broken.with
    return <h1>Roles, drawn</h1>
  },
}))

const told = () => waitFor(() => expect(joining.faults.length).toBeGreaterThan(0))

describe('a screen that fails', () => {
  beforeEach(() => {
    // React prints what a boundary catches.
    vi.spyOn(console, 'error').mockImplementation(() => {})
    broken.with = new TypeError('Cannot read properties of undefined')
  })
  afterEach(() => vi.restoreAllMocks())

  it('says so inside the application, which stays usable, and tells the server', async () => {
    open('/roles?scope=team')
    const alert = await screen.findByRole('alert')
    within(alert).getByText('Something went wrong on this page')
    await told()
    // Only the path of the address, and nothing of the page.
    expect(joining.faults[0]).toMatchObject({ kind: 'TypeError', message: 'Cannot read properties of undefined', page: '/' })
    expect(joining.faults[0].stack).toContain('TypeError')
    // The menu is still there, and another page works.
    click(within(screen.getByRole('navigation', { name: 'Main' })).getByRole('link', { name: 'Dashboard' }))
    await screen.findByRole('heading', { name: 'Dashboard' })
    expect(screen.queryByRole('alert')).toBeNull()
    expect(where()).toBe('/')
  })

  it('offers to reload, and a way to the start', async () => {
    const reload = vi.spyOn(page, 'reload').mockImplementation(() => {})
    open('/roles')
    await screen.findByRole('alert')
    press('Reload')
    expect(reload).toHaveBeenCalledOnce()
    expect(screen.getByRole('link', { name: 'Go to the start' }).getAttribute('href')).toBe('/')
  })

  it('explains a page file that could not be fetched', async () => {
    broken.with = new TypeError('Failed to fetch dynamically imported module: https://app.test/assets/roles-page-abc.js')
    open('/roles')
    within(await screen.findByRole('alert')).getByText('This page could not be loaded')
  })

  it('is caught even outside the application’s own screens', async () => {
    const Broken = (): never => {
      throw new Error('before anything was drawn')
    }
    render(<CrashBoundary whole><Broken /></CrashBoundary>)
    within(screen.getByRole('main')).getByRole('alert')
    await told()
  })
})

describe('reporting faults', () => {
  it('says each once, and only a few', async () => {
    for (let i = 0; i < 3; i++) reportFault(new Error('the same'))
    for (let i = 0; i < 20; i++) reportFault(new Error(`number ${i}`))
    await waitFor(() => expect(joining.faults).toHaveLength(faultsPerLoad))
    expect(joining.faults.filter((f) => f.message === 'the same')).toHaveLength(1)
  })

  it('leaves the server’s refusals alone, and keeps what is sent short', async () => {
    reportFault(new DataError('You do not have permission to do this.', {}, 403))
    reportFault(new Error('x'.repeat(5000)))
    await told()
    expect(joining.faults).toHaveLength(1)
    expect(joining.faults[0].message).toHaveLength(2000)
  })

  it('hears what nothing else catches, until told to stop', async () => {
    const stop = watchFaults()
    window.dispatchEvent(new ErrorEvent('error', { error: new RangeError('in a click') }))
    window.dispatchEvent(new ErrorEvent('error', { message: 'ResizeObserver loop limit exceeded' }))
    const rejected = Object.assign(new Event('unhandledrejection'), { reason: new Error('nobody waited') })
    window.dispatchEvent(rejected)
    window.dispatchEvent(Object.assign(new Event('unhandledrejection'), { reason: 'a word, not an error' }))
    await waitFor(() => expect(joining.faults.map((f) => f.message)).toEqual(['in a click', 'nobody waited']))
    stop()
    const handled = (event: Event) => event.preventDefault() // so that the test's own browser does not print it
    window.addEventListener('error', handled)
    window.dispatchEvent(new ErrorEvent('error', { error: new Error('after stopping'), cancelable: true }))
    window.removeEventListener('error', handled)
    expect(joining.faults).toHaveLength(2)
  })

  it('gives up quietly if the server cannot be told', async () => {
    setTransport(async () => {
      throw new Error('offline')
    })
    expect(() => reportFault(new Error('lost'))).not.toThrow()
    await new Promise((r) => setTimeout(r, 20))
    setTransport(fakeServer)
  })
})
