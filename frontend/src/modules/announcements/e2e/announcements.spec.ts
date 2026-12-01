// An announcement in a real browser: written by an administrator, and put away by someone it is for.
import { expect, test } from '@playwright/test'

import { act, as, dialog, digits, done } from '../../../../e2e/helpers'

test.skip(!process.env.SEED_PASSWORD, 'SEED_PASSWORD is not set: run `make e2e`')

test('publish an announcement, and put it away', async ({ browser }) => {
  const admin = await as(browser, 'superadmin@example.com')
  const member = await as(browser, 'member@example.com')
  const title = `News ${digits(5)}`

  await admin.page.goto('/admin/announcements')
  await admin.page.getByRole('button', { name: 'New announcement' }).click()
  const form = dialog(admin.page, 'New announcement')
  await form.getByLabel('Title in English').fill(title)
  await form.getByLabel('Text in English').fill('The menu has moved.')
  await form.getByLabel('Title in हिन्दी').fill(`समाचार ${title}`)
  await form.getByLabel('Text in हिन्दी').fill('मेनू बदल गया है।')
  await form.getByRole('button', { name: 'Publish' }).click()
  await done(admin.page, 'The announcement is published.')

  await member.page.reload()
  const banner = member.page.getByRole('region', { name: title })
  await expect(banner).toContainText('The menu has moved.')
  await banner.getByRole('button', { name: `Dismiss ${title}` }).click()
  await expect(banner).toHaveCount(0)
  await member.page.reload()
  await expect(member.page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await expect(banner).toHaveCount(0)

  // It is still there for those who have not put it away.
  await expect(admin.page.getByRole('region', { name: title })).toBeVisible()
  await act(admin.page, title, 'Remove')
  await admin.page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click()
  await expect(admin.page.getByRole('region', { name: title })).toHaveCount(0)
  expect([...admin.problems, ...member.problems]).toEqual([])
  await Promise.all([admin.context.close(), member.context.close()])
})
