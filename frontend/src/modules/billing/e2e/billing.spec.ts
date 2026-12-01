// Billing from plan to receipt, with the team's owner and an administrator each in a browser of their own: a plan is
// started, cash is recorded, money is given back, and both save the invoice as a document.
import { readFile } from 'node:fs/promises'

import { type Locator, type Page, expect, test } from '@playwright/test'

import { digits, join, messageTo, watch } from '../../../../e2e/helpers'

const password = 'a first long password'

const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })
const title = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })
/** A line of the invoice's sums. */
const sum = (page: Page, label: string) => page.getByRole('table', { name: 'Lines' }).getByRole('row').filter({ has: page.getByRole('cell', { name: label, exact: true }) })

/** Presses a download button and returns what was saved. */
async function save(page: Page, button: Locator) {
  const [download] = await Promise.all([page.waitForEvent('download'), button.click()])
  return { name: download.suggestedFilename(), data: await readFile(await download.path()) }
}

async function pick(page: Page, label: string, option: string | RegExp) {
  await page.getByRole('combobox', { name: label }).click()
  await page.getByRole('option', { name: option }).click()
}

test('bill a team, take cash for it, give some back, and hand over the invoice', async ({ page, request, browser }) => {
  test.setTimeout(150_000)
  // The sample administrator of the temporary stack; its password is made by scripts/init-env.sh.
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')

  const problems = await watch(page)
  const owner = await join(page, request, password)
  const team = `Ledger ${digits(5)}`
  await page.goto('/settings/teams')
  await page.getByRole('button', { name: 'Create team' }).click()
  await dialog(page, 'Create a team').getByLabel('Name').fill(team)
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(title(page, team)).toBeVisible()
  const address = new URL(page.url()).pathname

  const context = await browser.newContext()
  const admin = await context.newPage()
  const adminProblems = await watch(admin)
  await admin.goto('/sign-in')
  await admin.getByLabel('Email').fill('superadmin@example.com')
  await admin.getByLabel('Password', { exact: true }).fill(adminPassword!)
  await admin.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(admin.getByRole('button', { name: /^Account of/ })).toBeVisible()

  await admin.goto('/admin/billing/subscriptions')
  await admin.getByRole('button', { name: 'Put a team on a plan' }).click()
  await pick(admin, 'Team', `${team} (Nia Park)`)
  await pick(admin, 'Plan', /^Team · USD 49\.00 a month/)
  await admin.getByRole('button', { name: 'Start plan' }).click()
  await expect(admin.getByText('The Team plan has started.')).toBeVisible()

  // The owner hears of it by email, with a link to the invoice.
  const link = (await messageTo(request, owner, /https?:\/\/\S+\/billing\/invoices\/[0-9a-f-]{36}/))[0]
  await page.goto(link)
  await expect(page.getByRole('heading', { level: 1, name: /^Invoice INV-\d{4}-\d{6}$/ })).toBeVisible()
  const number = (await page.getByRole('heading', { level: 1 }).innerText()).replace('Invoice ', '')
  await expect(sum(page, 'To pay')).toContainText('USD 49.00')
  const theirs = await save(page, page.getByRole('button', { name: 'Download PDF' }))
  expect(theirs.name).toBe(`${number}.pdf`)
  expect(theirs.data.subarray(0, 5).toString()).toBe('%PDF-')

  await admin.goto('/admin/billing/invoices')
  await admin.getByLabel('Search this list').fill(number)
  await admin.getByRole('link', { name: number }).click()
  await expect(title(admin, `Invoice ${number}`)).toBeVisible()
  await admin.getByRole('button', { name: 'Record payment' }).click()
  const record = dialog(admin, 'Record a cash payment')
  await record.getByLabel('Amount (USD)').fill('60')
  await record.getByRole('button', { name: 'Record payment' }).click()
  await expect(record.getByText(/Only USD 49\.00 is left to pay/)).toBeVisible()
  await record.getByLabel('Amount (USD)').fill('20')
  await record.getByLabel('Reference number').fill('RCPT-1')
  await record.getByLabel('Notes').fill('Counted at the desk')
  await record.getByRole('button', { name: 'Record payment' }).click()
  await expect(sum(admin, 'To pay')).toContainText('USD 29.00')
  await expect(admin.getByText('Counted at the desk')).toBeVisible()

  await page.reload()
  await expect(sum(page, 'To pay')).toContainText('USD 29.00')
  await expect(page.getByRole('cell', { name: 'RCPT-1', exact: true })).toBeVisible()
  await expect(page.getByText('Counted at the desk')).toHaveCount(0)

  await admin.getByRole('button', { name: 'Record payment' }).click()
  await record.getByRole('button', { name: 'Record payment' }).click()
  await expect(sum(admin, 'To pay')).toContainText('USD 0.00')
  await admin.getByRole('button', { name: 'Actions for the payment of USD 20.00' }).click()
  await admin.getByRole('menuitem', { name: 'Record a refund' }).click()
  await dialog(admin, 'Record a refund').getByLabel('Amount (USD)').fill('5')
  await dialog(admin, 'Record a refund').getByRole('button', { name: 'Record refund' }).click()
  await expect(sum(admin, 'Given back')).toContainText('USD 5.00')
  const receipt = await save(admin, admin.getByRole('button', { name: 'Download PDF' }))
  expect(receipt.data.subarray(0, 5).toString()).toBe('%PDF-')

  // The team's own pages say the same.
  await page.goto(`${address}/billing`)
  await expect(page.getByRole('group', { name: 'Current plan' })).toContainText('Team · USD 49.00 a month')
  await expect(page.getByRole('group', { name: 'To pay' })).toContainText('USD 0.00')
  await expect(page.getByRole('group', { name: 'Paid this year' })).toContainText('USD 44.00')
  await page.goto('/settings/billing')
  await expect(page.getByRole('group', { name: `Invoice ${number}` })).toContainText('Nothing to pay')
  const again = await save(page, page.getByRole('button', { name: `Download invoice ${number}` }))
  expect(again.name).toBe(`${number}.pdf`)

  // Administration is not the owner's, whatever they type.
  await page.goto('/admin/billing/invoices')
  await expect(page.getByText('You cannot open this page')).toBeVisible()

  expect([...problems, ...adminProblems]).toEqual([])
  await context.close()
})
