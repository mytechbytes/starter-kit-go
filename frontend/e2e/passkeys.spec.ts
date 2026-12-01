// Passkeys in a real browser, with a device played by Chrome's own virtual authenticator: added, used to sign in and as
// the second step, and removed.
import { type Page, expect, test } from '@playwright/test'

import { appCode, join, signIn, signOut, watch } from './helpers'

const password = 'a first long password'

/** Gives the browser a device that holds passkeys and says its owner unlocked it. */
async function device(page: Page) {
  const session = await page.context().newCDPSession(page)
  await session.send('WebAuthn.enable')
  const { authenticatorId } = await session.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  })
  return { held: async () => (await session.send('WebAuthn.getCredentials', { authenticatorId })).credentials.length }
}

const dialog = (page: Page, name: string | RegExp) => page.getByRole('dialog', { name })
const fits = (page: Page) =>
  expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), { message: page.url() }).toBeLessThanOrEqual(0)

test('add a passkey, sign in with it, take the second step with it, and remove it', async ({ page, request }) => {
  test.setTimeout(150_000)
  const problems = await watch(page)
  const phone = await device(page)
  const email = await join(page, request, password)

  await page.goto('/settings/security')
  await page.getByRole('button', { name: 'Add a passkey' }).click()
  await dialog(page, 'Add a passkey').getByLabel('Name').fill('Test phone')
  await dialog(page, 'Add a passkey').getByLabel('Current password', { exact: true }).fill(password)
  await dialog(page, 'Add a passkey').getByRole('button', { name: 'Continue' }).click()
  await expect(page.getByText('The passkey is added.')).toBeVisible()
  await expect(page.getByRole('group', { name: 'Test phone' })).toContainText('Never used.')
  expect(await phone.held()).toBe(1)

  // No address to type: the device knows whose it is.
  await signOut(page)
  await page.getByRole('button', { name: 'Sign in with a passkey' }).click()
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await page.goto('/settings/security')
  await expect(page.getByRole('group', { name: 'Test phone' })).toContainText('Last used')

  // With two-step verification on, the password asks for a code, or for the passkey instead.
  await page.getByRole('button', { name: 'Turn on 2-step verification' }).click()
  await dialog(page, 'Turn on 2-step verification').getByLabel('Current password', { exact: true }).fill(password)
  await dialog(page, 'Turn on 2-step verification').getByRole('button', { name: 'Continue' }).click()
  const setup = dialog(page, 'Set up your authenticator app')
  const key = (await setup.locator('code').textContent())!
  await setup.getByLabel('Code from the app').fill(appCode(key))
  await setup.getByRole('button', { name: 'Turn on' }).click()
  await page.getByRole('button', { name: 'I have saved them' }).click()
  await signOut(page)
  await signIn(page, email, password)
  await expect(page.getByRole('heading', { name: 'Two-step verification' })).toBeVisible()
  await page.getByRole('button', { name: 'Use a passkey instead' }).click()
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  // And a passkey alone asks for no code.
  await signOut(page)
  await page.getByRole('button', { name: 'Sign in with a passkey' }).click()
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()

  // On a telephone, in Hindi and the dark, the page still fits.
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/settings/security')
  await expect(page.getByRole('group', { name: 'Test phone' })).toBeVisible()
  await page.getByRole('button', { name: 'Theme: System' }).click()
  await page.getByRole('menuitemradio', { name: 'Dark' }).click()
  await page.getByRole('button', { name: 'Language: English' }).click()
  await page.getByRole('menuitemradio', { name: 'हिन्दी' }).click()
  await expect(page.getByRole('button', { name: 'पासकी जोड़ें' })).toBeVisible()
  await fits(page)
  await page.screenshot({ path: 'test-results/passkeys-phone-hindi.png', fullPage: true })
  await page.getByRole('button', { name: 'भाषा: हिन्दी' }).click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()

  await page.getByRole('button', { name: 'Remove Test phone' }).click()
  await dialog(page, 'Remove Test phone?').getByLabel('Current password', { exact: true }).fill(password)
  await dialog(page, 'Remove Test phone?').getByRole('button', { name: 'Remove' }).click()
  await expect(page.getByText('The passkey is removed.')).toBeVisible()
  await expect(page.getByRole('group', { name: 'Test phone' })).toHaveCount(0)
  // The device still holds it; the application no longer accepts it.
  await signOut(page)
  await page.getByRole('button', { name: 'Sign in with a passkey' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'could not be checked' })).toBeVisible()
  expect(problems).toEqual([])
})
