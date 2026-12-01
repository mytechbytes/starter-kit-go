// Billing switched off by an administrator while someone else is using it, and on again.
import { expect, test } from '@playwright/test'

import { signIn, watch } from '../../../../e2e/helpers'

test('switch billing off and on again', async ({ page, browser, request }) => {
  test.setTimeout(90_000)
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')
  const states = async () => (await (await request.get('/api/v1/features')).json()).features

  const context = await browser.newContext()
  const owner = await context.newPage()
  const ownerProblems = await watch(owner)
  await owner.goto('/sign-in')
  await signIn(owner, 'owner@example.com', adminPassword!)
  await expect(owner.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await owner.goto('/settings/billing')
  const sections = owner.getByRole('navigation', { name: 'Settings sections' })
  await expect(sections.getByRole('link', { name: 'Billing' })).toBeVisible()

  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await page.goto('/admin/features')
  const billing = page.getByRole('switch', { name: 'Billing' })
  const menu = page.getByRole('navigation', { name: 'Main' })
  await expect(menu.getByRole('button', { name: 'Billing' })).toBeVisible()
  await billing.click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Switch off' }).click()
  await expect(page.getByText('Billing is off.')).toBeVisible()
  await expect(menu.getByRole('button', { name: 'Billing' })).toHaveCount(0)
  try {
    expect((await states()).billing).toBe(false)
    await owner.reload()
    await expect(owner.getByText('This feature is switched off')).toBeVisible()
    await expect(sections.getByRole('link', { name: 'Billing' })).toHaveCount(0)
    // The server refuses it too, whatever a screen offers.
    const refused = await owner.request.get('/api/v1/billing/plans')
    expect(refused.status()).toBe(403)
    expect((await refused.json()).error.code).toBe('feature_disabled')
  } finally {
    // The other tests need it.
    await billing.click()
    await expect.poll(async () => (await states()).billing).toBe(true)
  }
  await owner.reload()
  await expect(sections.getByRole('link', { name: 'Billing' })).toBeVisible()

  expect([...problems, ...ownerProblems]).toEqual([])
  await context.close()
})
