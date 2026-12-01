// What only a real browser shows: that the built files draw, and that a strict Content-Security-Policy refuses nothing.
import { type Page, expect, test } from '@playwright/test'

async function watch(page: Page) {
  const problems: string[] = []
  await page.exposeFunction('reportProblem', (what: string) => problems.push(what))
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) => {
      void (window as unknown as { reportProblem: (s: string) => void }).reportProblem(`${e.violatedDirective} ${e.blockedURI}`)
    })
  })
  page.on('pageerror', (error) => problems.push(error.message))
  page.on('console', (message) => message.type() === 'error' && problems.push(message.text()))
  return problems
}

async function signIn(page: Page, email: string) {
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill('Demo@12345') // the demo password of data.json
  await page.getByRole('button', { name: 'Sign in' }).click()
}

test('an administrator signs in, uses the dashboard and signs out', async ({ page }) => {
  const problems = await watch(page)
  const response = await page.goto('/')
  expect(response?.headers()['content-security-policy']).toContain("default-src 'self'")
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await signIn(page, 'admin@example.com')

  const performance = page.getByRole('region', { name: 'Platform performance' })
  await expect(performance.locator('svg.recharts-surface')).toBeVisible()
  expect((await performance.locator('svg.recharts-surface').boundingBox())!.width).toBeGreaterThan(200)
  await page.getByRole('combobox', { name: 'Period' }).click()
  await page.getByRole('option', { name: 'Last 7 days' }).click()
  await expect(page).toHaveURL(/range=7d/)

  // Reloading keeps the sign-in.
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByRole('combobox', { name: 'Find a page' }).fill('permissions')
  await page.keyboard.press('Enter')
  // Each tick sits in the middle of its column, which only a real browser can tell.
  const box = page.getByRole('checkbox', { name: 'Manager: Delete users' })
  const offCentre = await box.evaluate((el) => {
    const middle = (e: Element) => e.getBoundingClientRect().x + e.getBoundingClientRect().width / 2
    return Math.abs(middle(el) - middle(el.closest('td')!))
  })
  expect(offCentre).toBeLessThan(1)
  await box.click()
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Saved 1 role.')).toBeVisible()

  await page.getByRole('button', { name: /^Account of/ }).click()
  await page.getByRole('menuitem', { name: 'Account settings' }).click()
  await page.getByRole('link', { name: 'Workspace' }).click()
  await page.getByRole('switch', { name: 'Allow registration' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await page.getByRole('button', { name: /^Account of/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  expect(problems).toEqual([])
})

test('a viewer sees less, and the list works', async ({ page }) => {
  const problems = await watch(page)
  await page.goto('/sign-in?next=/users')
  await signIn(page, 'viewer@example.com')
  await expect(page.getByRole('link', { name: 'Asha Novak' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add user' })).toBeHidden()
  await page.getByRole('button', { name: 'Filters' }).click()
  await page.getByRole('combobox', { name: 'Status' }).click()
  await page.getByRole('option', { name: 'Invited' }).click()
  await page.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByText('1–4 of 4 results')).toBeVisible()
  await page.getByRole('button', { name: 'Grid view' }).click()
  await expect(page.getByRole('table')).toBeHidden()
  await page.goto('/settings/workspace')
  await expect(page.getByText('You cannot open this page')).toBeVisible()
  expect(problems).toEqual([])
})

test('someone new registers', async ({ page }) => {
  const problems = await watch(page)
  await page.goto('/register')
  await page.getByLabel('Name').fill('Nia Park')
  await page.getByLabel('Email').fill('nia@example.com')
  await page.getByLabel('Password', { exact: true }).fill('long enough')
  await page.getByLabel('Password again', { exact: true }).fill('long enough')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('button', { name: 'Account of Nia Park' })).toBeVisible()
  expect(problems).toEqual([])
})

test('a forgotten password is replaced through the emailed link', async ({ page }) => {
  const problems = await watch(page)
  await page.goto('/sign-in')
  await page.getByRole('link', { name: 'Forgot password?' }).click()
  // Both pages have an email box: wait for the right one.
  await expect(page.getByRole('heading', { name: 'Forgot password' })).toBeVisible()
  await page.getByLabel('Email').fill('viewer@example.com')
  await page.getByRole('button', { name: 'Send the link' }).click()
  await page.getByRole('link', { name: 'Open the password link' }).click()
  await expect(page.getByText('For viewer@example.com')).toBeVisible()
  // A reload keeps the link, which is in the address.
  await page.reload()
  await page.getByLabel('New password', { exact: true }).fill('a brand new one')
  await page.getByLabel('New password again', { exact: true }).fill('a brand new one')
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByText('Your password is changed.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await page.getByLabel('Email').fill('viewer@example.com')
  await page.getByLabel('Password', { exact: true }).fill('a brand new one')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  expect(problems).toEqual([])
})

test('an invited person joins', async ({ page }) => {
  const problems = await watch(page)
  await page.goto('/sign-in?next=/users/new')
  await signIn(page, 'admin@example.com')
  await page.getByLabel('Name').fill('Nia Park')
  await page.getByLabel('Email').fill('nia@example.com')
  await page.getByRole('button', { name: 'Add user' }).click()
  await page.getByRole('link', { name: 'Open the invitation' }).click()
  await page.getByRole('button', { name: 'Sign out and continue' }).click()
  await page.getByLabel('Password', { exact: true }).fill('long enough')
  await page.getByLabel('Password again', { exact: true }).fill('long enough')
  await page.getByRole('button', { name: 'Create my account' }).click()
  await expect(page.getByRole('button', { name: 'Account of Nia Park' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  expect(problems).toEqual([])
})

test('the profile, a data export and deleting the account', async ({ page }) => {
  const problems = await watch(page)
  await page.goto('/sign-in?next=/profile')
  await signIn(page, 'manager@example.com')
  await expect(page.getByRole('heading', { name: 'Priya Menon' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Job information' }).getByRole('cell', { name: 'Operations', exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Compensation' }).click()
  await expect(page.getByText('6,400.00 USD per month')).toBeVisible()

  await page.goto('/settings/export')
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download' }).click()
  expect((await download).suggestedFilename()).toBe('my-data.json')

  await page.getByRole('link', { name: 'Delete account' }).click()
  await page.getByRole('button', { name: 'Delete my account' }).click()
  await page.getByLabel('Current password', { exact: true }).fill('Demo@12345')
  await page.getByRole('button', { name: 'Delete account', exact: true }).click()
  await expect(page.getByText('Your account is deleted.')).toBeVisible()
  await expect(page).toHaveURL(/\/sign-in$/)
  expect(problems).toEqual([])
})
