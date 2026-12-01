// A page that fails in a real browser: the screen says so and offers a way on, the server is told, and its figures show
// it. The figures are not answered where the application is.
import { type APIRequestContext, expect, test } from '@playwright/test'

import { join, watch } from './helpers'

// One address for each server instance: a fault is counted by whichever of them was told of it.
const metricsAt = (process.env.E2E_METRICS_URL ?? 'http://localhost:9190/metrics').split(',')

async function browserFaults(request: APIRequestContext) {
  const counts = await Promise.all(metricsAt.map(async (address) => {
    const text = await (await request.get(address)).text()
    return Number(text.match(/^starterkit_faults_total\{source="browser"\} (\d+)/m)?.[1])
  }))
  return counts.reduce((sum, n) => sum + n, 0)
}

test('a page that cannot be loaded shows a way on, and is counted', async ({ page, request }) => {
  await watch(page)
  await join(page, request, 'a first long password')
  const before = await browserFaults(request)
  expect(before).toBeGreaterThanOrEqual(0)

  // As after an update: the page's own file is gone.
  await page.route(/\/assets\/notifications-page-[^/]*\.js$/, (route) => route.abort())
  const reported = page.waitForResponse((r) => r.url().endsWith('/api/v1/errors'))
  await page.goto('/notifications')
  await expect(page.getByRole('alert').getByText('This page could not be loaded')).toBeVisible()
  expect((await reported).status()).toBe(204)
  await expect.poll(() => browserFaults(request)).toBeGreaterThan(before)
  // The rest of the application is there and works.
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Settings' }).click()
  await expect(page.getByRole('region', { name: 'My profile' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)

  // Once the file is back, reloading brings the page.
  await page.goto('/notifications')
  await expect(page.getByRole('alert')).toBeVisible()
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Reload' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Notifications' })).toBeVisible()

  // An error nothing catches reaches the server too.
  const caught = page.waitForRequest((r) => r.url().endsWith('/api/v1/errors'))
  await page.evaluate(() => setTimeout(() => {
    throw new RangeError('thrown by the browser test')
  }))
  expect((await caught).postDataJSON()).toMatchObject({ kind: 'RangeError', message: 'thrown by the browser test', page: '/notifications' })

  const outside = await (await request.get('/metrics')).text()
  expect(outside).not.toContain('starterkit_')
})
