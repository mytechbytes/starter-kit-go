// Billing switched off by an administrator: what the screens stop offering until it is on again.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { featuresApi } from '@/api'
import { switches } from '@/test/fake-api/features'
import { answer, click, open } from '@/test/render'

const off = (key: string) => {
  switches.flags.find((f) => f.key === key)!.enabled = false
}
const flag = (name: string) => screen.findByRole('switch', { name })
const isOn = (element: HTMLElement) => element.getAttribute('aria-checked') === 'true'
const menu = () => within(screen.getByRole('navigation', { name: 'Main' }))

describe('billing switched off', () => {
  it('switch a built-in feature off after asking, and the menu follows', async () => {
    open('/admin/features')
    const billing = await flag('Billing')
    expect(isOn(billing)).toBe(true)
    await waitFor(() => menu().getByRole('button', { name: 'Billing' }))
    click(billing)
    await answer('Switch off')
    await screen.findByText('Billing is off.')
    await waitFor(() => expect(menu().queryByRole('button', { name: 'Billing' })).toBeNull())
    expect((await featuresApi.states()).billing).toBe(false)
    // On again without a question.
    click(await flag('Billing'))
    await screen.findByText('Billing is on.')
    await waitFor(() => menu().getByRole('button', { name: 'Billing' }))
  })

})

describe('billing while it is off', () => {
  it('has no pages, tabs or settings', async () => {
    off('billing')
    for (const path of ['/admin/billing', '/admin/billing/plans', '/teams/t1/billing', '/teams/t1/billing/invoices', '/settings/billing']) {
      open(path)
      await screen.findByText('This feature is switched off')
      cleanup()
    }
    open('/teams/t1')
    const tabs = await screen.findByRole('navigation', { name: 'Team sections' })
    within(tabs).getByRole('link', { name: 'Members' })
    expect(within(tabs).queryByRole('link', { name: 'Billing' })).toBeNull()
    cleanup()
    open('/settings/profile')
    const sections = within(await screen.findByRole('navigation', { name: 'Settings sections' }))
    sections.getByRole('link', { name: 'Security' })
    expect(sections.queryByRole('link', { name: 'Billing' })).toBeNull()
  })
})
