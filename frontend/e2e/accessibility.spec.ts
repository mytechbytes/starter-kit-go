// Accessibility in a real browser, against WCAG 2.1 at level AA: what can be checked by a program, on every page, in
// light, in dark and on a narrow screen. The checks a program cannot make are listed in docs/ACCESSIBILITY.md.
import AxeBuilder from '@axe-core/playwright'
import { type Page, expect, test } from '@playwright/test'

import { signIn, modulePages, hasModule } from './helpers'

const standard = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
const adminPassword = process.env.SEED_PASSWORD

/** Waits until a page has drawn what it reads from the server. */
async function settled(page: Page) {
  await expect(page.locator('h1, [data-slot=card-title]').first()).toBeVisible()
  await expect(page.locator('[data-slot=skeleton]')).toHaveCount(0)
}

/** What fades in is judged once it is there. */
async function quiet(page: Page) {
  // A menu or dialog just asked for may not have begun yet.
  await page.waitForTimeout(250)
  await page.evaluate(() => Promise.all(document.getAnimations()
    .filter((a) => a.effect?.getTiming().iterations !== Infinity).map((a) => a.finished.catch(() => null))))
}

/** Adds what fails on the page as it is now to the findings: each rule once for each element. */
async function check(page: Page, where: string, findings: Map<string, string>) {
  await quiet(page)
  const { violations } = await new AxeBuilder({ page }).withTags(standard).analyze()
  for (const violation of violations) {
    for (const node of violation.nodes) {
      const key = `${violation.id} ${node.target.join(' ')}`
      if (!findings.has(key)) findings.set(key, `${where}: ${violation.id} — ${node.target.join(' ')}\n    ${node.failureSummary?.replace(/\n/g, ' ')} ${node.html.slice(0, 200)}`)
    }
  }
}

async function first(page: Page, path: string): Promise<string> {
  const answer = await page.request.get(`/api/v1${path}`)
  expect(answer.ok(), `${path}: ${answer.status()}`).toBe(true)
  return (await answer.json()).items[0].id
}

/** An issued invoice of a team, made if there is none, so that the pages of invoices have one to show. */
async function anInvoice(page: Page, team: string): Promise<string> {
  const listed = await (await page.request.get(`/api/v1/admin/billing/invoices?q=Acme&status=pending`)).json()
  if (listed.items[0]) return listed.items[0].id
  const headers = { Origin: new URL(page.url()).origin, 'X-Requested-With': 'XMLHttpRequest' }
  const made = await page.request.post('/api/v1/admin/billing/invoices', {
    headers,
    data: { teamId: team, currency: 'INR', items: [{ description: 'A month', quantity: 1, unitAmountMinor: 10000 }], taxRateBps: 0, taxLabel: '' },
  })
  expect(made.ok(), await made.text()).toBe(true)
  const { id } = await made.json()
  expect((await page.request.post(`/api/v1/admin/billing/invoices/${id}/issue`, { headers })).ok()).toBe(true)
  return id
}

/** Every page of an administrator and of one's own account, with the records of the sample installation. */
async function administration(page: Page) {
  const user = await first(page, '/admin/users?q=member@example.com')
  const role = await first(page, '/admin/roles?pageSize=100')
  const team = await first(page, '/admin/teams?q=Acme')
  // A record of each kind a module's pages need.
  const invoice = hasModule('billing') ? await anInvoice(page, team) : ''
  return [
    '/', '/users', '/users/new', `/users/${user}`, '/users/deleted', '/roles', '/roles/new', '/roles/permissions', `/roles/${role}`,
    '/admin/teams', `/admin/teams/${team}`, '/admin/teams/deleted', '/admin/audit', '/admin/messages', '/admin/templates',
    '/admin/templates/account.welcome/email', '/admin/translations', '/admin/features', ...modulePages('administration'),
    ...(invoice ? modulePages('records').map((path) => path.replace('{invoice}', invoice)) : []),
    '/profile', '/profile?tab=activity', '/profile?tab=access', '/settings/profile', '/settings/security', '/settings/teams',
    '/settings/members', '/settings/notifications', '/settings/workspace', '/settings/export', '/settings/delete',
    '/settings/security/history', '/settings/security/activity', '/notifications', '/theme',
  ]
}

/** The pages of a team, as its owner sees them. */
async function ofTheirTeam(page: Page) {
  const team = await first(page, '/teams?q=Acme')
  const member = await first(page, `/teams/${team}/members`)
  const invoice = hasModule('billing') ? await first(page, `/teams/${team}/billing/invoices`) : ''
  return [
    '/profile', '/settings/security', `/teams/${team}`, `/teams/${team}/members`, `/teams/${team}/members/${member}`,
    `/teams/${team}/invitations`, `/teams/${team}/roles`,
    ...(invoice ? [`/teams/${team}/billing/invoices/${invoice}`] : []),
    ...modulePages('team').map((path) => path.replace('{team}', team)),
  ]
}

async function enter(page: Page, email: string) {
  await page.goto('/sign-in')
  await signIn(page, email, adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
}

const looks = [
  { name: 'light', scheme: 'light', size: { width: 1280, height: 900 } },
  { name: 'dark', scheme: 'dark', size: { width: 1280, height: 900 } },
  { name: 'narrow', scheme: 'light', size: { width: 320, height: 700 } },
] as const

for (const look of looks) {
  test(`pages anyone may open, ${look.name}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: look.scheme, reducedMotion: 'reduce' })
    await page.setViewportSize(look.size)
    const findings = new Map<string, string>()
    for (const path of ['/sign-in', '/register', '/forgot-password', '/terms', '/privacy', '/reset-password', '/verify-email', '/accept-invitation', '/team-invitation']) {
      await page.goto(path)
      await settled(page)
      await check(page, path, findings)
      await expectFits(page, path, findings)
      await expectNamed(page, path, findings)
    }
    expect([...findings.values()]).toEqual([])
  })

  test(`every page of someone signed in, ${look.name}`, async ({ page, browser }) => {
    test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')
    test.setTimeout(600_000)
    await page.emulateMedia({ colorScheme: look.scheme, reducedMotion: 'reduce' })
    await enter(page, 'superadmin@example.com')
    await page.setViewportSize(look.size)
    const findings = new Map<string, string>()
    const visit = async (on: Page, paths: string[]) => {
      for (const path of paths) {
        await on.goto(path)
        await settled(on)
        await check(on, path, findings)
        await expectFits(on, path, findings)
        await expectNamed(on, path, findings)
      }
    }
    await visit(page, await administration(page))
    const theirs = await browser.newContext({ colorScheme: look.scheme, reducedMotion: 'reduce' })
    const owner = await theirs.newPage()
    await enter(owner, 'owner@example.com')
    await owner.setViewportSize(look.size)
    await visit(owner, await ofTheirTeam(owner))
    await theirs.close()
    // What is open over a page is checked too.
    await page.goto('/users')
    await settled(page)
    if (hasModule('search')) {
      await page.keyboard.press('Control+k')
      await page.getByRole('combobox', { name: 'Find a page or record' }).fill('ex')
      await expect(page.getByRole('group', { name: 'People' })).toBeVisible()
      await check(page, 'search', findings)
      await page.keyboard.press('Escape')
    }
    await page.getByRole('button', { name: 'Add user' }).click()
    await expect(page.getByRole('dialog', { name: 'Add user' })).toBeVisible()
    await check(page, 'the dialog that adds a user', findings)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: /^Account of/ }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await check(page, 'the account menu', findings)
    await page.keyboard.press('Escape')
    // The menu stays in the page while it closes, and the next one would make two.
    await expect(page.getByRole('menu')).toBeHidden()
    await page.getByRole('button', { name: /^Notifications/ }).click()
    await expect(page.getByRole('menu')).toBeVisible()
    await check(page, 'the notifications menu', findings)

    expect([...findings.values()]).toEqual([])
  })
}

/** Each page says in the browser's tab what it is. */
async function expectNamed(page: Page, path: string, findings: Map<string, string>) {
  const title = await page.title()
  if (!/^.+ · Starter Kit$/.test(title)) findings.set(`title ${path}`, `${path}: the page's title is "${title}"`)
}

/** A narrow screen scrolls in one direction only (reflow): what is wide, such as a table, scrolls within itself. */
async function expectFits(page: Page, path: string, findings: Map<string, string>) {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  if (over > 0) findings.set(`reflow ${path}`, `${path}: the page is ${over}px wider than the screen`)
}

test('what is wrong with a field is read with it', async ({ page }) => {
  await page.goto('/register')
  await page.getByRole('button', { name: 'Create account' }).click()
  const email = page.getByLabel('Email')
  await expect(email).toHaveAttribute('aria-invalid', 'true')
  await expect(email).toHaveAccessibleDescription(/\S/)
})

test('the keyboard reaches the content first, and a new page is announced', async ({ page }) => {
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await page.goto('/theme')
  await settled(page)
  await page.keyboard.press('Tab')
  const skip = page.getByRole('link', { name: 'Skip to content' })
  await expect(skip).toBeFocused()
  await expect(skip).toBeInViewport()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('main')).toBeFocused()
  // Following the menu moves to the new page's content, so that it is read.
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Settings' }).click()
  await expect(page).toHaveTitle('Account settings · Starter Kit')
  await expect(page.getByRole('main')).toBeFocused()
})
