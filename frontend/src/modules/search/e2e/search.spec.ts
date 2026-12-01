// Search in a real browser: someone new finds their own team by the keyboard, and nothing of another's.
import { expect, test } from '@playwright/test'

import { digits, join, watch } from '../../../../e2e/helpers'

test('someone new finds only what is theirs', async ({ page, request }) => {
  test.setTimeout(120_000)
  const problems = await watch(page)
  await join(page, request, 'a first long password')
  const name = `Orbit ${digits(6)}`
  await page.goto('/settings/teams')
  await page.getByRole('button', { name: 'Create team' }).click()
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill(name)
  await page.getByRole('dialog').getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page.getByText(name).first()).toBeVisible()

  // Found by the keyboard alone, and opened.
  await page.keyboard.press('Control+k')
  const box = page.getByRole('combobox', { name: 'Find a page or record' })
  await box.fill(name)
  await expect(page.getByRole('group', { name: 'Teams' }).getByRole('option', { name })).toBeVisible()
  await box.press('Enter')
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()

  // Another's team is not to be found, nor the people in it.
  for (const words of ['Acme', 'owner@example.com']) {
    await page.keyboard.press('Control+k')
    await page.getByRole('combobox', { name: 'Find a page or record' }).fill(words)
    await expect(page.getByText('Nothing found.')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toHaveCount(0)
  }
  expect(problems).toEqual([])
})
