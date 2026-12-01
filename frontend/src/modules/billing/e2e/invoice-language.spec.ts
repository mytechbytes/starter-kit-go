// An invoice in Hindi, in a real browser against the running application.
import { expect, test } from '@playwright/test'
import { readFile } from 'node:fs/promises'

import { signIn } from '../../../../e2e/helpers'

test('an invoice is downloaded in the language of the screens', async ({ page }) => {
  const secret = process.env.SEED_PASSWORD
  test.skip(!secret, 'SEED_PASSWORD is not set: run `make e2e`')
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', secret!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await page.goto('/admin/billing/invoices')
  await page.getByRole('link', { name: /^INV-/ }).first().click()

  const save = async (button: string) => {
    const waiting = page.waitForEvent('download')
    await page.getByRole('button', { name: button }).click()
    const download = await waiting
    return { address: download.url(), data: await readFile(await download.path()) }
  }
  const english = await save('Download')
  expect(english.address).toContain('language=en')
  expect(english.data.subarray(0, 5).toString()).toBe('%PDF-')

  await page.getByRole('button', { name: 'Language: English' }).click()
  await page.getByRole('menuitemradio', { name: 'हिन्दी' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'hi')
  const hindi = await save('डाउनलोड करें')
  expect(hindi.address).toContain('language=hi')
  expect(hindi.data.subarray(0, 5).toString()).toBe('%PDF-')
  // The document in Hindi draws its words as shapes, and so is the larger.
  expect(hindi.data.length).toBeGreaterThan(english.data.length + 5_000)
  // The account's own language is put back for the tests that follow.
  await page.getByRole('button', { name: 'भाषा: हिन्दी' }).click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
})
