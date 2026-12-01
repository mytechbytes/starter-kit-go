// Theme and language, in a real browser: applied before the page draws, kept across visits, carried to the account,
// heard in what the server says and writes, and reworded by an administrator.
import { type Page, expect, test } from '@playwright/test'

import { digits, emailedLink, messageTo, signIn, watch } from './helpers'

const password = 'a first long password'

const background = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor)

async function pickFromMenu(page: Page, button: string, choice: string) {
  await page.getByRole('button', { name: button }).click()
  await page.getByRole('menuitemradio', { name: choice }).click()
}

test('light, dark or as the device says: kept, and there before the page draws', async ({ page }) => {
  const problems = await watch(page)
  const html = page.locator('html')
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/sign-in')
  await expect(html).toHaveAttribute('data-theme', 'light')
  const light = await background(page)

  await pickFromMenu(page, 'Theme: System', 'Dark')
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await expect.poll(() => background(page)).not.toBe(light)
  // Without the application's own scripts, what is applied is applied by the one that runs first.
  await page.route(/\/assets\/.*\.js$/, (route) => route.abort())
  await page.reload()
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await page.unrouteAll()
  await page.reload()

  // "System" follows the device, and changes with it while the page is open.
  await pickFromMenu(page, 'Theme: Dark', 'System')
  await expect(html).toHaveAttribute('data-theme', 'light')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(html).toHaveAttribute('data-theme', 'dark')
  await pickFromMenu(page, 'Theme: System', 'Light')
  await expect(html).toHaveAttribute('data-theme', 'light')
  await expect.poll(() => background(page)).toBe(light)
  expect(problems).toEqual([])
})

test('join in Hindi: the screens, the refusals, the email and the account all speak it', async ({ page, request, browser }) => {
  test.setTimeout(120_000)
  const problems = await watch(page)
  await page.goto('/sign-in')
  await pickFromMenu(page, 'Language: English', 'हिन्दी')
  await expect(page.getByRole('heading', { name: 'साइन इन करें' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'hi')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'साइन इन करें' })).toBeVisible()

  // The server's own refusal.
  await page.getByLabel('ईमेल').fill(`nobody-${digits(6)}@example.com`)
  await page.getByLabel('पासवर्ड', { exact: true }).fill('not the password')
  await page.getByRole('button', { name: 'साइन इन करें', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('ईमेल या पासवर्ड गलत है।')

  const email = `e2e-hi-${Date.now()}-${digits(4)}@example.com`
  await page.goto('/register')
  await page.getByLabel('पहला नाम').fill('Nia')
  await page.getByLabel('उपनाम').fill('Park')
  await page.getByLabel('ईमेल').fill(email)
  await page.getByLabel('पासवर्ड', { exact: true }).fill(password)
  await page.getByLabel('पासवर्ड दोबारा', { exact: true }).fill(password)
  await page.getByRole('checkbox').first().click()
  await page.getByRole('button', { name: 'खाता बनाएँ' }).click()
  await expect(page.getByRole('heading', { name: 'अपना ईमेल देखें' })).toBeVisible()
  // The email is written in the language the person was reading.
  await page.goto((await messageTo(request, email, /पुष्टि करें[\s\S]*?(https?:\/\/\S+#token=[A-Za-z0-9_-]+)/))[1])
  await page.getByLabel('पासवर्ड', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'पुष्टि करें और साइन इन करें' }).click()
  await expect(page.getByRole('button', { name: /^Nia Park का खाता,/ })).toBeVisible()

  // Another device, set to English, follows the account.
  const context = await browser.newContext({ locale: 'en-US' })
  const other = await context.newPage()
  const otherProblems = await watch(other)
  await other.goto('/sign-in')
  await signIn(other, email, password)
  await expect(other.getByRole('button', { name: /^Nia Park का खाता,/ })).toBeVisible()
  await pickFromMenu(other, 'भाषा: हिन्दी', 'English')
  await expect(other.getByRole('button', { name: /^Account of Nia Park,/ })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('button', { name: /^Account of Nia Park,/ })).toBeVisible()
  expect([...problems, ...otherProblems]).toEqual([])
  await context.close()
})

test('a browser set to Hindi is answered in it from the first page', async ({ browser }) => {
  const context = await browser.newContext({ locale: 'hi-IN' })
  const page = await context.newPage()
  const problems = await watch(page)
  await page.goto('/sign-in')
  await expect(page.getByRole('heading', { name: 'साइन इन करें' })).toBeVisible()
  expect(problems).toEqual([])
  await context.close()
})

test('an administrator rewords the screens and the mobile app, and takes it back', async ({ page, request }) => {
  test.setTimeout(90_000)
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')
  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()

  const english = 'People who can sign in.'
  const mine = `Everyone with an account ${digits(5)}.`
  const row = page.getByRole('row').filter({ hasText: english }).first()
  await page.goto(`/admin/translations?language=en&q=${encodeURIComponent(english)}`)
  await row.getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  await page.getByRole('dialog', { name: 'Edit text' }).getByLabel('Wording').fill(mine)
  await page.getByRole('dialog', { name: 'Edit text' }).getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('The wording is saved.')).toBeVisible()
  await page.goto('/users')
  await expect(page.getByText(mine)).toBeVisible()
  await page.goto(`/admin/translations?language=en&q=${encodeURIComponent(english)}`)
  await row.getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: 'Undo the change' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Use built-in' }).click()
  await page.goto('/users')
  await expect(page.getByText(english)).toBeVisible()

  // A text for the mobile app, served to it by the public address, with no sign-in.
  const key = `e2e.greeting${digits(6)}`
  await page.goto('/admin/translations?platform=mobile&language=en')
  await page.getByRole('button', { name: 'Add text' }).click()
  await page.getByRole('dialog', { name: 'Add text' }).getByLabel('Key').fill(key)
  await page.getByRole('dialog', { name: 'Add text' }).getByLabel('English').fill('Hello')
  await page.getByRole('dialog', { name: 'Add text' }).getByRole('button', { name: 'Add', exact: true }).click()
  await expect(page.getByText(`Added ${key}.`)).toBeVisible()
  const served = async (language: string) => (await (await request.get(`/api/v1/i18n/mobile/${language}`)).json()).messages[key]
  expect(await served('en')).toBe('Hello')
  await page.goto(`/admin/translations?platform=mobile&language=hi&q=${key}`)
  await page.getByRole('row').filter({ hasText: key }).getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  await page.getByRole('dialog', { name: 'Edit text' }).getByLabel('Wording').fill('नमस्ते')
  await page.getByRole('dialog', { name: 'Edit text' }).getByRole('button', { name: 'Save' }).click()
  await expect.poll(() => served('hi')).toBe('नमस्ते')

  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Export' }).click()
  expect((await download).suggestedFilename()).toBe('mobile.hi.json')
  await page.goto('/admin/templates?language=hi')
  await expect(page.getByRole('link', { name: /पासवर्ड|Open/ }).first()).toBeVisible()
  expect(problems).toEqual([])
})
