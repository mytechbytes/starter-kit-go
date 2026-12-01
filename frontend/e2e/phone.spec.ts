// On a telephone: the menu opens from the side, nothing pushes the page wider than the screen, and the main tasks work
// by touch.
import { type Page, devices, expect, test } from '@playwright/test'

import { hasModule, join, signIn, watch, modulePages } from './helpers'

const password = 'a first long password'
const { viewport, userAgent, deviceScaleFactor, isMobile, hasTouch } = devices['Pixel 7']
test.use({ viewport, userAgent, deviceScaleFactor, isMobile, hasTouch })

/** The page must not scroll sideways: what is wider than the screen scrolls within itself. */
async function fits(page: Page) {
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), { message: page.url() }).toBeLessThanOrEqual(0)
}

async function visit(page: Page, paths: string[]) {
  for (const path of paths) {
    await page.goto(path)
    await expect(page.getByRole('heading').first()).toBeVisible()
    await expect(page.locator('[data-slot="skeleton"]')).toHaveCount(0)
    await fits(page)
  }
}

test('join, find your way by the menu, and read every page of your own', async ({ page, request }) => {
  test.setTimeout(150_000)
  const problems = await watch(page)
  await visit(page, ['/sign-in', '/register', '/forgot-password', '/terms'])
  await join(page, request, password)
  await visit(page, [
    '/', '/profile', '/profile?tab=access', '/settings/profile', '/settings/security', '/settings/security/history',
    '/settings/teams', '/settings/members', ...(hasModule('billing') ? ['/settings/billing'] : []), '/settings/notifications', '/notifications',
  ])

  await page.goto('/')
  await page.getByRole('button', { name: 'Toggle Sidebar' }).tap()
  const menu = page.getByRole('dialog')
  await menu.getByRole('link', { name: 'Settings' }).tap()
  await expect(page).toHaveURL(/\/settings\/profile$/)
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // The top bar still holds the theme and the language.
  await page.getByRole('button', { name: 'Theme: System' }).tap()
  await page.getByRole('menuitemradio', { name: 'Dark' }).tap()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.getByRole('button', { name: 'Language: English' }).tap()
  await page.getByRole('menuitemradio', { name: 'हिन्दी' }).tap()
  await expect(page.getByRole('button', { name: 'बदलाव सहेजें' })).toBeVisible()
  await visit(page, ['/', '/settings/security', '/settings/notifications', '/notifications'])
  expect(problems).toEqual([])
})

test('an administrator’s lists and forms fit the screen, in both languages', async ({ page }) => {
  test.setTimeout(150_000)
  const adminPassword = process.env.SEED_PASSWORD
  test.skip(!adminPassword, 'SEED_PASSWORD is not set: run `make e2e`')
  const problems = await watch(page)
  const pages = [
    '/', '/users', '/users/deleted', '/users/new', '/roles', '/roles/permissions', '/admin/teams', '/admin/audit', '/admin/messages', '/admin/features',
    '/admin/templates', '/admin/translations', '/admin/translations?tab=languages', '/settings/workspace',
    '/admin/teams/deleted', ...modulePages('administration'),
  ]
  await page.goto('/sign-in')
  await signIn(page, 'superadmin@example.com', adminPassword!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  await visit(page, pages)
  await page.goto('/')
  await page.getByRole('button', { name: 'Language: English' }).tap()
  await page.getByRole('menuitemradio', { name: 'हिन्दी' }).tap()
  await expect(page.locator('html')).toHaveAttribute('lang', 'hi')
  await visit(page, pages)
  // The sample account is left as it was found.
  await page.getByRole('button', { name: 'भाषा: हिन्दी' }).tap()
  await page.getByRole('menuitemradio', { name: 'English' }).tap()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  expect(problems).toEqual([])
})
