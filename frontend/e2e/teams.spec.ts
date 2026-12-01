// A team from beginning to end, with three people in three browsers: real invitations by email, a real logo, and what
// each of them can reach as their place in the team changes.
import { type Browser, type Page, expect, test } from '@playwright/test'

import { digits, join, messageTo, signOut, watch } from './helpers'

const password = 'a first long password'
const invitationLink = /https?:\/\/\S+\/team-invitation#token=[A-Za-z0-9_-]+/

const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })
const title = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })

/** Another person, in a browser of their own. */
async function visitor(browser: Browser) {
  const context = await browser.newContext()
  const page = await context.newPage()
  return { page, problems: await watch(page), close: () => context.close() }
}

async function invite(page: Page, email: string) {
  await page.getByRole('button', { name: 'Invite member' }).click()
  await dialog(page, 'Invite member').getByLabel('Email').fill(email)
  await page.getByRole('button', { name: 'Send invitation' }).click()
  await expect(page.getByRole('row').filter({ hasText: email })).toContainText('Invited')
}

test('make a team, bring people in, change what they may do, and hand it on', async ({ page, request, browser }) => {
  test.setTimeout(120_000)
  const problems = await watch(page)
  const owner = await join(page, request, password)
  const team = `Rocket ${digits(5)}`

  await page.goto('/settings/teams')
  await page.getByRole('button', { name: 'Create team' }).click()
  await dialog(page, 'Create a team').getByLabel('Name').fill(team)
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(title(page, team)).toBeVisible()
  const switcher = page.getByRole('button', { name: new RegExp(`^Current team: ${team},.*Switch team$`) })
  await expect(switcher).toBeVisible()
  const address = new URL(page.url()).pathname

  const logo = await page.evaluate(() => {
    const canvas = Object.assign(document.createElement('canvas'), { width: 500, height: 300 })
    canvas.getContext('2d')!.fillRect(0, 0, 500, 300)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  await page.getByLabel('Logo file').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: Buffer.from(logo, 'base64') })
  await expect(page.getByText('The logo is changed.')).toBeVisible()
  await expect.poll(() => switcher.locator('img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(256)

  // Someone without an account creates it from the invitation.
  await page.getByRole('link', { name: 'Members', exact: true }).click()
  await expect(title(page, 'Members')).toBeVisible()
  const newcomer = `e2e-new-${Date.now()}-${digits(4)}@example.com`
  await invite(page, newcomer)
  const iris = await visitor(browser)
  await iris.page.goto((await messageTo(request, newcomer, invitationLink))[0])
  await expect(iris.page.getByRole('heading', { name: `Join ${team}` })).toBeVisible()
  await iris.page.getByLabel('First name').fill('Iris')
  await iris.page.getByLabel('Password', { exact: true }).fill(password)
  await iris.page.getByLabel('Password again', { exact: true }).fill(password)
  await iris.page.getByRole('checkbox', { name: /I accept/ }).click()
  await iris.page.getByRole('button', { name: 'Create account and join' }).click()
  await expect(title(iris.page, team)).toBeVisible()
  await expect(iris.page.getByRole('button', { name: new RegExp(`^Current team: ${team},.*Switch team$`) })).toBeVisible()
  // The picture of a team is for its members: this one has just become one.
  await expect.poll(() => iris.page.getByRole('region', { name: 'Details' }).locator('img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(256)
  await expect(iris.page.getByText('Your role in this team does not include changing it.')).toBeVisible()
  await messageTo(request, owner, /Iris accepted your invitation/)

  // Someone with an account signs in to accept.
  const other = await visitor(browser)
  const known = await join(other.page, request, password)
  await signOut(other.page)
  await invite(page, known)
  await other.page.goto((await messageTo(request, known, invitationLink))[0])
  await other.page.getByLabel('Password', { exact: true }).fill(password)
  await other.page.getByRole('button', { name: 'Sign in and accept' }).click()
  await expect(title(other.page, team)).toBeVisible()

  await page.reload()
  await page.getByRole('button', { name: 'Actions for Iris' }).click()
  await page.getByRole('menuitem', { name: 'Change role' }).click()
  await page.getByRole('combobox', { name: 'Role' }).click()
  await page.getByRole('option', { name: 'Team Admin' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('row').filter({ hasText: newcomer })).toContainText('Team Admin')

  // Removed, and the team is gone for them at once.
  await page.getByRole('row').filter({ hasText: known }).getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: 'Remove' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click()
  await expect(page.getByRole('row').filter({ hasText: known })).toHaveCount(0)
  await other.page.reload()
  await expect(other.page.getByText('There is nothing at this address.')).toBeVisible()
  await messageTo(request, known, /You are no longer in the team/)

  await page.goto(address)
  await page.getByRole('button', { name: 'Transfer ownership' }).click()
  await dialog(page, 'Transfer ownership').getByRole('combobox', { name: 'New owner' }).click()
  await page.getByRole('option', { name: new RegExp(newcomer) }).click()
  await page.getByLabel('Current password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Transfer', exact: true }).click()
  await expect(page.getByText('The team has a new owner.')).toBeVisible()
  await page.getByRole('button', { name: 'Leave team' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Leave' }).click()
  await expect(page.getByText(`You left ${team}.`)).toBeVisible()
  await expect(page.getByRole('group', { name: team })).toHaveCount(0)

  await iris.page.goto(address)
  await iris.page.getByRole('button', { name: 'Delete team' }).click()
  await iris.page.getByLabel('Current password', { exact: true }).fill(password)
  await iris.page.getByRole('button', { name: 'Delete for good' }).click()
  await expect(iris.page.getByText(`Deleted ${team}.`)).toBeVisible()
  await expect(iris.page.getByRole('group', { name: team })).toHaveCount(0)

  // The one refusal above is the browser reporting it, not a fault.
  expect([...problems, ...iris.problems, ...other.problems]).toEqual([])
  await iris.close()
  await other.close()
})
