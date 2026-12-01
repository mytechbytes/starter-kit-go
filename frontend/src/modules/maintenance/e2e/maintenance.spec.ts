// Maintenance mode in a real browser: changes are refused to those who may not make them, and everyone is told.
import { expect, test } from '@playwright/test'

import { as, dialog, digits, done, send } from '../../../../e2e/helpers'

test.skip(!process.env.SEED_PASSWORD, 'SEED_PASSWORD is not set: run `make e2e`')

test('switch maintenance mode on and off', async ({ browser }) => {
  const admin = await as(browser, 'superadmin@example.com')
  const member = await as(browser, 'member@example.com')
  const notice = `Moving house ${digits(5)}.`

  await admin.page.goto('/admin/maintenance')
  await admin.page.getByRole('button', { name: 'Switch on' }).click()
  const asked = dialog(admin.page, 'Switch maintenance mode on?')
  await asked.getByLabel('Notice in English').fill(notice)
  await asked.getByRole('button', { name: 'Switch on' }).click()
  try {
    await done(admin.page, 'Maintenance mode is on.')
    await expect(admin.page.getByText('You can still make changes.')).toBeVisible()

    await member.page.reload()
    await expect(member.page.getByText(notice)).toBeVisible()
    const refused = await send(member.page, 'put', '/profile/language', { language: 'en' })
    expect(refused.status()).toBe(503)
    expect((await refused.json()).error.code).toBe('maintenance')
    expect((await member.page.request.get('/api/v1/profile')).status()).toBe(200)
    // Someone signed out is told too, and can sign in.
    const late = await as(browser, 'outsider@example.com')
    await expect(late.page.getByText(notice)).toBeVisible()
    await late.context.close()
  } finally {
    // The other tests need it off.
    await admin.page.getByRole('button', { name: 'Switch off', exact: true }).click()
    await admin.page.getByRole('alertdialog').getByRole('button', { name: 'Switch off' }).click()
    await done(admin.page, 'Maintenance mode is off.')
  }
  expect((await send(member.page, 'put', '/profile/language', { language: 'en' })).status()).toBe(204)
  await member.page.reload()
  await expect(member.page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await expect(member.page.getByText(notice)).toHaveCount(0)
  expect([...admin.problems, ...member.problems]).toEqual([])
  await Promise.all([admin.context.close(), member.context.close()])
})
