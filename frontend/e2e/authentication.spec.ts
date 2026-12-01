// Joining and signing in, end to end: the browser, the web server, the API, the worker and the mail it sends.
import { expect, test } from '@playwright/test'

import { digits, messageTo, signOut, watch } from './helpers'

const link = /https?:\/\/\S+#token=[A-Za-z0-9_-]+/

test('register by email, confirm, stay signed in, and replace a forgotten password', async ({ page, context, request, browser }) => {
  const problems = await watch(page)
  const email = `e2e-${Date.now()}-${digits(4)}@example.com`

  await page.goto('/register')
  await page.getByLabel('First name').fill('Nia')
  await page.getByLabel('Last name').fill('Park')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill('a first long password')
  await expect(page.getByText(/Password strength: /)).toBeVisible()
  await page.getByLabel('Password again', { exact: true }).fill('a first long password')
  await page.getByRole('checkbox', { name: /I accept/ }).click()
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()

  await page.goto((await messageTo(request, email, link))[0])
  await expect(page.getByText(`For ${email}`)).toBeVisible()
  await page.getByLabel('Password', { exact: true }).fill('a first long password')
  await page.getByRole('button', { name: 'Confirm and sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Nia Park' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Teams' })).toContainText("Nia Park's team")
  await expect(page.getByRole('region', { name: 'Activity' })).toContainText('signed in')

  // The cookies are out of reach of scripts, and nothing is kept where scripts can read it.
  const cookies = await context.cookies()
  expect(cookies.filter((c) => /_token$/.test(c.name)).map((c) => [c.name, c.httpOnly, c.sameSite]).sort()).toEqual([
    ['access_token', true, 'Lax'],
    ['refresh_token', true, 'Lax'],
  ])
  expect(await page.evaluate(() => document.cookie + JSON.stringify({ ...sessionStorage }) + JSON.stringify({ ...localStorage }))).not.toMatch(/eyJ/)

  // The access token running out goes unnoticed: it is renewed.
  const before = cookies.find((c) => c.name === 'refresh_token')!.value
  await context.clearCookies({ name: 'access_token' })
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Nia Park' })).toBeVisible()
  expect((await context.cookies()).find((c) => c.name === 'refresh_token')!.value).not.toBe(before)

  // A second device, signed out by "everywhere".
  const other = await browser.newContext()
  const phone = await other.newPage()
  await phone.goto('/sign-in')
  await phone.getByLabel('Email').fill(email)
  await phone.getByLabel('Password', { exact: true }).fill('a first long password')
  await phone.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(phone.getByRole('heading', { name: 'Nia Park' })).toBeVisible()
  await page.goto('/settings/security')
  await page.getByRole('button', { name: 'Sign out of every device' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Sign out' }).click()
  await expect(page.getByText('You are signed out on every device.')).toBeVisible()
  await phone.reload()
  await expect(phone.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await other.close()

  await page.getByRole('link', { name: 'Forgot password?' }).click()
  // The sign-in page has an Email input too: wait until it has gone.
  await expect(page.getByRole('heading', { name: 'Forgot password' })).toBeVisible()
  await page.getByLabel('Email').fill(email)
  await page.getByRole('button', { name: 'Send the link' }).click()
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
  await page.goto((await messageTo(request, email, /https?:\/\/\S+\/reset-password#token=[A-Za-z0-9_-]+/))[0])
  await page.getByLabel('New password', { exact: true }).fill('a second long password')
  await page.getByLabel('New password again', { exact: true }).fill('a second long password')
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByText('Your password is changed. Sign in with the new one.')).toBeVisible()

  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill('a first long password')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByText('Email or password is wrong.')).toBeVisible()
  await page.getByLabel('Password', { exact: true }).fill('a second long password')
  await page.getByRole('checkbox', { name: /Remember me/ }).click()
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Nia Park' })).toBeVisible()
  expect((await context.cookies()).find((c) => c.name === 'refresh_token')!.expires).toBeGreaterThan(Date.now() / 1000 + 29 * 86_400)
  await signOut(page)
  expect((await context.cookies()).filter((c) => /_token$/.test(c.name))).toEqual([])
  expect(problems).toEqual([])
})

test('join with a mobile number and a code sent to it', async ({ page, request }) => {
  const problems = await watch(page)
  const number = `98${digits(8)}`
  await page.goto('/register?method=mobile')
  await expect(page.getByRole('combobox', { name: 'Country' })).toContainText('India (+91)')
  await page.getByLabel('Mobile number').fill(number)
  await page.getByRole('button', { name: 'Send me a code' }).click()
  await expect(page.getByText(`+91${number}`)).toBeVisible()
  const [, code] = await messageTo(request, `91${number}@sms.test`, /\b(\d{6})\b/)
  await page.getByLabel('Code').fill(code)
  await page.getByRole('button', { name: 'Continue' }).click()

  await expect(page.getByRole('heading', { name: 'Almost done' })).toBeVisible()
  await page.getByLabel('First name').fill('Ravi')
  await page.getByRole('checkbox', { name: /I accept/ }).click()
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Ravi' })).toBeVisible()
  await expect(page.getByRole('complementary', { name: 'About you' })).toContainText(`+91${number}`)
  await signOut(page)
  expect(problems).toEqual([])
})
