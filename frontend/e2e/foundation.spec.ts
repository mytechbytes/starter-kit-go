// What only a real browser against the real server shows: the built files draw under the Content-Security-Policy, and
// the screens and the API understand each other.
import { expect, test } from '@playwright/test'

import { watch } from './helpers'

test('a visitor is sent to sign in, and the screens follow the server’s settings', async ({ page }) => {
  const problems = await watch(page)
  const response = await page.goto('/users')
  expect(response?.headers()['content-security-policy']).toContain("default-src 'self'")
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await expect(page).toHaveURL(/\/sign-in\?next=%2Fusers$/)
  await expect(page.getByRole('link', { name: 'Mobile number' })).toBeVisible()
  await page.getByRole('link', { name: 'Create an account' }).click()
  await expect(page.getByRole('heading', { name: 'Create an account' })).toBeVisible()
  await expect(page.getByLabel('Email')).toBeVisible()
  expect(problems).toEqual([])
})

test('the API is reached on the same address and keeps its rules', async ({ request }) => {
  const ready = await request.get('/readyz')
  expect(ready.status()).toBe(200)
  expect(await ready.json()).toEqual({ status: 'ok', checks: { database: 'ok', schema: 'ok', cache: 'ok', storage: 'ok' } })

  const me = await request.get('/api/v1/auth/me')
  expect(me.status()).toBe(401)
  expect((await me.json()).error.code).toBe('unauthorized')
  expect(me.headers()['content-security-policy']).toBe("default-src 'none'; frame-ancestors 'none'")

  const withoutHeader = await request.post('/api/v1/auth/login', { data: {} })
  expect(withoutHeader.status()).toBe(403)
  const otherSite = await request.post('/api/v1/auth/login', { data: {}, headers: { 'X-Requested-With': 'x', Origin: 'https://evil.example' } })
  expect(otherSite.status()).toBe(403)
})
