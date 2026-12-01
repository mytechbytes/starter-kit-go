// One's own profile and security, end to end: a real file upload, a real authenticator code, real messages.
import { type Page, expect, test } from '@playwright/test'

import { appCode, digits, emailedLink, join, messageTo, signOut, watch } from './helpers'

const password = 'a first long password'

/** A picture made by the browser itself. */
const picture = async (page: Page) => {
  const data = await page.evaluate(() => {
    const canvas = Object.assign(document.createElement('canvas'), { width: 600, height: 400 })
    canvas.getContext('2d')!.fillRect(0, 0, 600, 400)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  return { name: 'me.png', mimeType: 'image/png', buffer: Buffer.from(data, 'base64') }
}

const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })

test('fill in the profile, with a picture, and change the contact details', async ({ page, request }) => {
  const problems = await watch(page)
  const email = await join(page, request, password)
  await expect(page.getByRole('region', { name: 'Complete your profile' })).toBeVisible()

  await page.goto('/settings/profile')
  await page.getByLabel('Picture file').setInputFiles(await picture(page))
  await expect(page.getByText('Your picture is changed.')).toBeVisible()
  const shown = page.getByRole('button', { name: /^Account of/ }).locator('img')
  await expect.poll(() => shown.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(256)
  await page.getByLabel('Company').fill('Acme')
  await page.getByRole('combobox', { name: 'Time zone' }).click()
  await page.getByRole('option', { name: 'Europe/London' }).click()
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('Your profile is saved.')).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Company')).toHaveValue('Acme')

  await page.goto('/settings/security')
  const number = `98${digits(8)}`
  await page.getByRole('button', { name: 'Add mobile number' }).click()
  await dialog(page, 'Add your mobile number').getByLabel('Mobile number').fill(number)
  await page.getByLabel('Current password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Send a code' }).click()
  const [, code] = await messageTo(request, `91${number}@sms.test`, /\b(\d{6})\b/)
  await dialog(page, 'Enter the code').getByLabel('Code').fill(code)
  await page.getByRole('button', { name: 'Confirm number' }).click()
  await expect(page.getByRole('group', { name: 'Mobile number' })).toContainText(`+91${number}`)

  const next = `new-${email}`
  await page.getByRole('button', { name: 'Change email address' }).click()
  await page.getByLabel('New email').fill(next)
  await page.getByLabel('Current password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Send the link' }).click()
  await expect(page.getByRole('group', { name: 'Email waiting to be confirmed' })).toContainText(next)
  await page.goto((await messageTo(request, next, emailedLink))[0])
  await page.getByRole('button', { name: 'Confirm this address' }).click()
  await expect(page.getByText('Your email address is confirmed.')).toBeVisible()
  await page.goto('/settings/security')
  await expect(page.getByRole('group', { name: 'Email address' })).toContainText(next)
  await messageTo(request, email, /Your account now uses/)

  await page.goto('/settings/export')
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download' }).click()
  expect((await download).suggestedFilename()).toBe('my-data.json')
  expect(problems).toEqual([])
})

test('protect the account with an authenticator app, review it, and delete it', async ({ page, request, browser }) => {
  const problems = await watch(page)
  const email = await join(page, request, password)

  await page.goto('/settings/security')
  await page.getByRole('button', { name: 'Turn on 2-step verification' }).click()
  await page.getByLabel('Current password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Continue' }).click()
  const setup = dialog(page, 'Set up your authenticator app')
  const image = setup.getByRole('img', { name: 'QR code for your authenticator app' })
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(220)
  const key = (await setup.locator('code').textContent())!
  await setup.getByLabel('Code from the app').fill(appCode(key))
  await setup.getByRole('button', { name: 'Turn on' }).click()
  const listed = page.getByRole('list', { name: 'Recovery codes' }).getByRole('listitem')
  await expect(listed).toHaveCount(10)
  const codes = await listed.allTextContents()
  await page.getByRole('button', { name: 'I have saved them' }).click()
  await expect(page.getByRole('group', { name: '2-step verification' })).toContainText('On')

  // Another device needs the second step.
  const other = await browser.newContext()
  const phone = await other.newPage()
  await phone.goto('/sign-in')
  await phone.getByLabel('Email').fill(email)
  await phone.getByLabel('Password', { exact: true }).fill(password)
  await phone.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(phone.getByRole('heading', { name: 'Two-step verification' })).toBeVisible()
  // The code that switched it on is spent: the next one the app will show.
  await phone.getByLabel('Code').fill(appCode(key, 1))
  await phone.getByRole('button', { name: 'Verify' }).click()
  await expect(phone.getByRole('heading', { name: 'Nia Park' })).toBeVisible()

  // The first device sees it, and signs it out.
  await page.reload()
  const sessions = page.getByRole('region', { name: 'Where you are signed in' })
  await expect(sessions.getByRole('button', { name: /^Sign out Chrome/ })).toHaveCount(1)
  await sessions.getByRole('button', { name: /^Sign out Chrome/ }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Sign out' }).click()
  await expect(sessions.getByRole('button', { name: /^Sign out Chrome/ })).toHaveCount(0)
  await phone.reload()
  await expect(phone.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await other.close()

  // A recovery code gets in without the app.
  await signOut(page)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.getByLabel('Code').fill(codes[0])
  await page.getByRole('button', { name: 'Verify' }).click()
  await expect(page.getByRole('heading', { name: 'Nia Park' })).toBeVisible()

  await page.goto('/settings/security/history')
  await expect(page.getByRole('table')).toContainText('Signed in')
  await page.getByRole('link', { name: 'Account activity' }).click()
  await expect(page.getByRole('table')).toContainText('urned on two-step verification')

  await page.goto('/settings/delete')
  await page.getByRole('button', { name: 'Delete my account' }).click()
  await page.getByLabel('Current password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Delete account' }).click()
  await expect(page.getByText('Your account is deleted.')).toBeVisible()
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByText('Email or password is wrong.')).toBeVisible()
  expect(problems).toEqual([])
})
