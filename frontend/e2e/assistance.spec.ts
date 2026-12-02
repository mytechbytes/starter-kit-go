// Helping people, end to end: someone locked out gets back in, a deleted account is brought back and erased, a team is
// changed from outside, and the records of it are read and saved.
import { type Page, expect, test } from '@playwright/test'
import { readFile } from 'node:fs/promises'

import { appCode, digits, join, messageTo, signIn, signOut, watch } from './helpers'

const password = 'a first long password'
const dialog = (page: Page, name: string | RegExp) => page.getByRole('dialog', { name })

async function find(page: Page, email: string) {
  await page.goto('/users')
  await page.getByLabel('Search this list').fill(email)
  await page.getByRole('row').filter({ hasText: email }).getByRole('link', { name: 'Nia Park', exact: true }).click()
  // A slow server may take a while over a person's page.
  await expect(page.getByRole('heading', { level: 1, name: 'Nia Park' })).toBeVisible({ timeout: 20_000 })
  return new URL(page.url()).pathname
}

async function act(page: Page, text: string, action: string) {
  await page.getByRole('row').filter({ hasText: text }).getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

test('let someone back in, restore and erase an account, and read what was recorded', async ({ page, request, browser }) => {
  test.setTimeout(180_000)
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')

  // Someone turns two-step verification on, and then loses the app and the codes.
  const context = await browser.newContext()
  const theirs = await context.newPage()
  const theirProblems = await watch(theirs)
  const email = await join(theirs, request, password)
  await theirs.goto('/settings/security')
  await theirs.getByRole('button', { name: 'Turn on 2-step verification' }).click()
  await theirs.getByLabel('Current password', { exact: true }).fill(password)
  await theirs.getByRole('button', { name: 'Continue' }).click()
  const setup = dialog(theirs, 'Set up your authenticator app')
  const key = (await setup.locator('code').textContent())!
  await setup.getByLabel('Code from the app').fill(appCode(key))
  await setup.getByRole('button', { name: 'Turn on' }).click()
  await theirs.getByRole('button', { name: 'I have saved them' }).click()
  await expect(theirs.getByRole('group', { name: '2-step verification' })).toContainText('On')

  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  const account = await find(page, email)
  await page.goto(`${account}?tab=registration`)
  await page.getByRole('region', { name: 'Help signing in' }).getByRole('button', { name: 'Turn off' }).click()
  const off = dialog(page, /Turn off two-step verification for/)
  await off.getByLabel('Current password', { exact: true }).fill(adminPassword!)
  await off.getByRole('button', { name: 'Turn off' }).click()
  await expect(page.getByText('Two-step verification is off for Nia Park.')).toBeVisible()
  await messageTo(request, email, /turned off two-step verification/)
  await theirs.reload()
  await expect(theirs.getByRole('heading', { name: 'Sign in' })).toBeVisible()

  // They have lost their address too: the account is moved to one they can read.
  const next = `moved-${email}`
  await page.getByRole('button', { name: 'Move account' }).click()
  const move = dialog(page, 'Move the account of Nia Park')
  await move.getByLabel('New email address').fill(next)
  await move.getByLabel('Current password', { exact: true }).fill(adminPassword!)
  await move.getByRole('button', { name: 'Send the link' }).click()
  await expect(page.getByText(`A link was sent to ${next}.`)).toBeVisible()
  await messageTo(request, email, /signing in cancels|sign in now/i)
  await theirs.goto((await messageTo(request, next, /https?:\/\/\S+\/verify-email#token=[A-Za-z0-9_-]+/))[0])
  await expect(theirs.getByRole('heading', { name: 'Get back into your account' })).toBeVisible()
  await theirs.getByLabel('New password', { exact: true }).fill('a second long password')
  await theirs.getByLabel('New password again', { exact: true }).fill('a second long password')
  await theirs.getByRole('button', { name: 'Choose password and sign in' }).click()
  await expect(theirs.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await signOut(theirs)
  await signIn(theirs, next, 'a second long password')
  await expect(theirs.getByRole('button', { name: /^Account of/ })).toBeVisible()

  // Into a team and out of it again.
  await page.goto('/admin/teams')
  await page.getByLabel('Search this list').fill('Acme')
  await page.getByRole('link', { name: 'Acme', exact: true }).click()
  await page.getByRole('button', { name: 'Add member' }).click()
  await dialog(page, 'Add member').getByLabel('Email').fill(next)
  await dialog(page, 'Add member').getByRole('combobox', { name: 'Role' }).click()
  await page.getByRole('option', { name: 'Member', exact: true }).click()
  await dialog(page, 'Add member').getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByRole('row').filter({ hasText: next })).toBeVisible()
  await theirs.goto('/settings/teams')
  await expect(theirs.getByRole('group', { name: 'Acme' })).toBeVisible()
  await act(page, next, 'Remove')
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click()
  await expect(page.getByRole('row').filter({ hasText: next })).toHaveCount(0)

  // Deleted, brought back, deleted again and erased.
  const remove = async () => {
    await page.goto(account)
    await page.getByRole('button', { name: 'Delete', exact: true }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
    await expect(page).toHaveURL(/\/users$/)
    await page.getByRole('link', { name: 'Deleted accounts' }).click()
    await page.getByLabel('Search this list').fill(next)
  }
  await remove()
  await act(page, next, 'Restore')
  await page.getByRole('alertdialog').getByRole('button', { name: 'Restore' }).click()
  await expect(page.getByText('Restored Nia Park.')).toBeVisible()
  await messageTo(request, next, /accept-invitation#token=/)
  await remove()
  await act(page, next, 'Erase data')
  const erase = dialog(page, 'Erase the data of Nia Park?')
  await erase.getByLabel('Current password', { exact: true }).fill(adminPassword!)
  await erase.getByRole('button', { name: 'Erase for good' }).click()
  await expect(page.getByText('The data is erased.')).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: next })).toHaveCount(0)

  // What was sent, and the record of it all as a file.
  await page.goto('/admin/messages')
  await expect(page.getByRole('heading', { level: 1, name: 'Sent messages' })).toBeVisible()
  await expect(page.getByRole('row').nth(1)).toBeVisible()
  await page.goto('/admin/audit?category=admin')
  await expect(page.getByRole('row').nth(1)).toBeVisible()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Export what is shown as a file' }).click()
  const file = await download
  expect(file.suggestedFilename()).toMatch(/^audit-log-\d{4}-\d{2}-\d{2}\.csv$/)
  const text = await readFile(await file.path(), 'utf8')
  expect(text.split('\n')[0]).toContain('When (UTC),Who')
  expect(text).toContain('user.recovery_started')
  expect(text).toContain('user.two_step_turned_off')
  expect(`${text}`).not.toContain(adminPassword!)

  expect([...problems, ...theirProblems]).toEqual([])
  await context.close()
})
