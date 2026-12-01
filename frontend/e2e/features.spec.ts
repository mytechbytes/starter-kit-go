// Feature flags in a real browser: an administrator adds a flag of their own, which code can ask about.
import { expect, test } from '@playwright/test'

import { digits, signIn, watch } from './helpers'

test('add a flag, switch it on and delete it', async ({ page, request }) => {
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')
  const states = async () => (await (await request.get('/api/v1/features')).json()).features

  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await page.goto('/admin/features')

  const key = `e2e.flag${digits(6)}`
  await page.getByRole('button', { name: 'Add flag' }).click()
  const add = page.getByRole('dialog', { name: 'Add flag' })
  await add.getByLabel('Key').fill(key)
  await add.getByLabel('Name').fill('Trial flag')
  await add.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByText('Added Trial flag.')).toBeVisible()
  expect((await states())[key]).toBe(false)
  const row = page.getByRole('group', { name: 'Trial flag' }).filter({ hasText: key })
  await row.getByRole('switch').click()
  await expect.poll(async () => (await states())[key]).toBe(true)
  await row.getByRole('button', { name: 'Delete Trial flag' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect.poll(async () => key in (await states())).toBe(false)

  expect(problems).toEqual([])
})
