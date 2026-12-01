// Administration with two people in two browsers: someone is added and takes up their account from the email, is given
// a role made for them, is suspended and let back, and meets a setting an administrator changed.
import { type Page, expect, test } from '@playwright/test'

import { digits, messageTo, signIn, watch } from './helpers'

const password = 'a first long password'
const invitationLink = /https?:\/\/\S+\/accept-invitation#token=[A-Za-z0-9_-]+/

const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })
const title = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })

async function pick(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click()
  await page.getByRole('option', { name: option, exact: true }).click()
}

test('add a person, give them a role, suspend them, and change what everyone is asked', async ({ page, request, browser }) => {
  test.setTimeout(150_000)
  // The sample administrator of the temporary stack; its password is made by scripts/init-env.sh.
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')

  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)

  // The dashboard reads the running application: its worker is there.
  const health = page.getByRole('region', { name: 'System health' })
  await expect(health.getByRole('listitem').filter({ hasText: 'Background worker' })).toContainText('Working')
  await expect(health.getByRole('listitem').filter({ hasText: 'Database version' })).toContainText('Working')
  await expect(page.getByRole('group', { name: 'Total users' })).toBeVisible()

  const tag = digits(5)
  const name = `Ada ${tag}`
  const email = `e2e-ada-${Date.now()}-${tag}@example.com`
  await page.goto('/users')
  await page.getByRole('button', { name: 'Add user' }).click()
  await dialog(page, 'Add user').getByLabel('Name').fill(name)
  await dialog(page, 'Add user').getByLabel('Email').fill(email)
  await dialog(page, 'Add user').getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByText(`Invited ${name}.`)).toBeVisible()

  const context = await browser.newContext()
  const theirs = await context.newPage()
  const theirProblems = await watch(theirs)
  await theirs.goto((await messageTo(request, email, invitationLink))[0])
  await expect(theirs.getByText(`For ${email}`)).toBeVisible()
  await theirs.getByLabel('Password', { exact: true }).fill(password)
  await theirs.getByLabel('Password again', { exact: true }).fill(password)
  await theirs.getByRole('checkbox', { name: /I accept/ }).click()
  await theirs.getByRole('button', { name: 'Create my account' }).click()
  await expect(title(theirs, name)).toBeVisible()
  await theirs.goto('/admin/audit')
  await expect(theirs.getByText('You cannot open this page')).toBeVisible()

  // A role made for the purpose reaches them at their next request.
  const role = `Auditor ${tag}`
  await page.goto('/roles')
  await page.getByRole('button', { name: 'Add role' }).click()
  await dialog(page, 'Add role').getByLabel('Name').fill(role)
  await dialog(page, 'Add role').getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByRole('link', { name: role })).toBeVisible()
  await page.goto('/roles/permissions')
  // Their own account stays theirs to use.
  for (const permission of ['View the audit log', 'View own profile', 'Edit own profile', 'View own notifications']) {
    await page.getByRole('checkbox', { name: `${role}: ${permission}`, exact: true }).click()
  }
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved 1 role.')).toBeVisible()
  await page.goto('/users')
  await page.getByLabel('Search this list').fill(email)
  await page.getByRole('link', { name, exact: true }).click()
  await expect(title(page, name)).toBeVisible()
  const account = new URL(page.url()).pathname
  await pick(page, 'Role', role)
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText(`Saved ${name}.`)).toBeVisible()

  await theirs.goto('/admin/audit')
  await expect(title(theirs, 'Audit log')).toBeVisible()
  await theirs.getByLabel('Search this list').fill(name)
  await expect(theirs.getByRole('row').filter({ hasText: "changed someone's role" })).toBeVisible()

  // Suspended, they are out at once; activated, they can come back.
  await page.getByRole('button', { name: 'Suspend', exact: true }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Suspend' }).click()
  await expect(page.getByText(`Suspended ${name}.`)).toBeVisible()
  await theirs.reload()
  await expect(theirs.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await signIn(theirs, email, password)
  await expect(theirs.getByRole('alert')).toContainText(/disabled/i)
  await messageTo(request, email, /suspended your account/)
  await page.getByRole('button', { name: 'Activate', exact: true }).click()
  await expect(page.getByText(`Activated ${name}.`)).toBeVisible()

  // A field an administrator adds is asked in everyone's profile.
  const label = `Badge ${tag}`
  await page.goto('/settings/workspace')
  await page.getByRole('button', { name: 'Add field' }).click()
  await dialog(page, 'Add profile field').getByLabel('Label').fill(label)
  await dialog(page, 'Add profile field').getByLabel('Key').fill(`badge${tag}`)
  await dialog(page, 'Add profile field').getByRole('button', { name: 'Add field' }).click()
  await expect(page.getByRole('group', { name: label })).toBeVisible()
  await signIn(theirs, email, password)
  await expect(theirs.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await theirs.goto('/settings/profile')
  await theirs.getByLabel(label).fill('B-17')
  await theirs.getByRole('button', { name: 'Save changes' }).click()
  await expect(theirs.getByText('Your profile is saved.')).toBeVisible()
  await page.getByRole('button', { name: `Remove ${label}` }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click()
  await expect(page.getByRole('group', { name: label })).toHaveCount(0)

  await page.goto(`${account}?tab=registration`)
  await expect(page.getByText('Sam Taylor', { exact: true }).first()).toBeVisible()
  await page.goto('/admin/teams')
  await page.getByLabel('Search this list').fill('Acme')
  await page.getByRole('link', { name: 'Acme', exact: true }).click()
  await expect(page.getByRole('link', { name: 'Jordan Lee' })).toBeVisible()

  expect([...problems, ...theirProblems]).toEqual([])
  await context.close()
})
