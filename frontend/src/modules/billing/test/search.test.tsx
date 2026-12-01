// Invoices among what a search finds.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { installed } from '@/test/fake-api/modules'
import { click, open, type, where } from '@/test/render'

describe.skipIf(!installed.includes('search'))('searching for invoices', () => {
  it('finds them and opens one', async () => {
    open('/theme')
    await screen.findByRole('heading', { name: 'Theme' })
    click(await screen.findByRole('button', { name: /^Search pages/ }))
    await screen.findByRole('dialog')
    type('Find a page or record', 'design')
    const invoices = await screen.findByRole('group', { name: 'Invoices' })
    expect(within(invoices).getByRole('option', { name: /INV-2026-000001.*Design.*Partly paid/ })).toBeTruthy()
    click(within(invoices).getByRole('option', { name: /INV-2026-000001/ }))
    await waitFor(() => expect(where()).toMatch(/^\/admin\/billing\/invoices\//))
  })

  it('shows someone only the ones they could open', async () => {
    open('/theme', 'viewer')
    await screen.findByRole('heading', { name: 'Theme' })
    click(await screen.findByRole('button', { name: /^Search pages/ }))
    await screen.findByRole('dialog')
    type('Find a page or record', 'INV-2026-000002')
    await screen.findByText('Nothing found.')
  })
})
