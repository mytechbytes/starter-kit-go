// The getting-started checklists in a real browser: someone new works through theirs, and puts a team's away.
import { expect, test } from '@playwright/test'

import { digits, join, watch } from '../../../../e2e/helpers'

test('someone new works through their checklist', async ({ page, request }) => {
  test.setTimeout(120_000)
  const problems = await watch(page)
  await join(page, request, 'a first long password')

  const list = page.getByRole('region', { name: 'Getting started' })
  await expect(list).toContainText('0 of 3 done')
  await list.getByRole('link', { name: 'Create a team, or join one' }).click()
  const name = `Orbit ${digits(6)}`
  await page.getByRole('button', { name: 'Create team' }).click()
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill(name)
  await page.getByRole('dialog').getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page.getByText(name).first()).toBeVisible()
  await page.goto('/profile')
  await expect(list).toContainText('1 of 3 done')

  await page.goto('/settings/teams')
  await page.getByRole('link', { name }).first().click()
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
  const team = page.getByRole('region', { name: 'Set up your team' })
  await expect(team).toContainText('0 of 3 done')
  await team.getByRole('button', { name: 'Hide' }).click()
  await expect(team).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
  await expect(team).toHaveCount(0)
  expect(problems).toEqual([])
})
