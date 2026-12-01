// Support and communication in a real browser, with an administrator in one browser and someone else in another:
// a deleted team brought back, viewing the application as someone, and a notification pushed to a browser.
import { type Browser, type Page, expect, test } from '@playwright/test'

import { act, as, dialog, digits, done, send, signIn, watch } from './helpers'

const secret = () => process.env.SEED_PASSWORD!
test.skip(!process.env.SEED_PASSWORD, 'SEED_PASSWORD is not set: run `make e2e`')

test('delete a team and bring it back', async ({ browser }) => {
  const admin = await as(browser, 'superadmin@example.com')
  const owner = await as(browser, 'owner@example.com')
  const name = `Passing ${digits(5)}`
  const made = await send(owner.page, 'post', '/teams', { name })
  expect(made.status()).toBe(201)
  const { id } = await made.json()

  await admin.page.goto('/admin/teams')
  await admin.page.getByLabel('Search this list').fill(name)
  await act(admin.page, name, 'Delete')
  await admin.page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await done(admin.page, `Deleted ${name}.`)
  expect((await owner.page.request.get(`/api/v1/teams/${id}`)).status()).toBe(404)

  await admin.page.getByRole('link', { name: 'Deleted teams' }).click()
  await admin.page.getByLabel('Search this list').fill(name)
  await act(admin.page, name, 'Restore')
  await admin.page.getByRole('alertdialog').getByRole('button', { name: 'Restore' }).click()
  await done(admin.page, `Restored ${name}.`)
  expect((await owner.page.request.get(`/api/v1/teams/${id}`)).status()).toBe(200)

  await admin.page.goto('/admin/audit')
  await admin.page.getByLabel('Search this list').fill(name)
  await expect(admin.page.getByRole('row').filter({ hasText: 'brought a deleted team back' })).toBeVisible()
  expect([...admin.problems, ...owner.problems]).toEqual([])
  await Promise.all([admin.context.close(), owner.context.close()])
})

test('view the application as someone, changing nothing', async ({ browser }) => {
  const admin = await as(browser, 'superadmin@example.com')
  const member = await as(browser, 'member@example.com')
  const { user } = await (await member.page.request.get('/api/v1/auth/me')).json()
  const reason = `Helping with a question ${digits(5)}`

  await admin.page.goto(`/users/${user.id}?tab=registration`)
  await admin.page.getByRole('button', { name: 'View as user' }).click()
  const form = dialog(admin.page, `View as ${user.name}?`)
  await form.getByLabel('Why').fill(reason)
  await form.getByLabel('Current password', { exact: true }).fill(secret())
  await form.getByRole('button', { name: 'Start viewing' }).click()
  const banner = admin.page.getByText(`You are viewing as ${user.name}. Nothing can be changed.`)
  await expect(banner).toBeVisible()
  // Their screens, and only what they may open.
  await admin.page.goto('/users')
  await expect(admin.page.getByText('You cannot open this page')).toBeVisible()
  await admin.page.goto('/settings/profile')
  await expect(banner).toBeVisible()
  const refused = await send(admin.page, 'put', '/profile/language', { language: 'en' })
  expect(refused.status()).toBe(403)
  expect((await refused.json()).error.code).toBe('view_only')

  // The person is told, with the reason.
  await member.page.goto('/notifications')
  await expect(member.page.getByText(reason).first()).toBeVisible()

  await admin.page.getByRole('button', { name: 'Stop viewing' }).click()
  await expect(admin.page).toHaveURL(new RegExp(`/users/${user.id}$`))
  await expect(banner).toHaveCount(0)
  await admin.page.goto('/admin/audit')
  await admin.page.getByLabel('Search this list').fill(user.name)
  await expect(admin.page.getByRole('row').filter({ hasText: 'began viewing the application as someone' }).first()).toBeVisible()
  expect([...admin.problems, ...member.problems]).toEqual([])
  await Promise.all([admin.context.close(), member.context.close()])
})

test('push a notification to a browser', async ({ browser }) => {
  const admin = await as(browser, 'superadmin@example.com')
  const context = await browser.newContext()
  await context.grantPermissions(['notifications'])
  // A browser under test cannot reach a real push service: what it would be given is made here, with a true key.
  await context.addInitScript(() => {
    let held: object | null = null
    const text = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
    PushManager.prototype.getSubscription = async () => held as PushSubscription | null
    PushManager.prototype.subscribe = async (options) => {
      const pair = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, ['deriveBits'])
      const p256dh = text(new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey)))
      const keys = { p256dh, auth: text(crypto.getRandomValues(new Uint8Array(16))) }
      held = {
        options: { applicationServerKey: (options!.applicationServerKey as Uint8Array).buffer },
        toJSON: () => ({ endpoint: `https://push.invalid/${p256dh.slice(-20)}`, keys }),
        unsubscribe: async () => {
          held = null
          return true
        },
      }
      return held as PushSubscription
    }
  })
  const page = await context.newPage()
  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'outsider@example.com', secret())
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()

  await page.goto('/settings/notifications')
  await page.getByRole('button', { name: 'Turn on' }).click()
  await done(page, 'Notifications will show on this device.')
  await expect(page.getByRole('switch', { name: 'Teams: Browser' })).toBeEnabled()

  // News of theirs is queued for the browser.
  const { user, teams } = await (await page.request.get('/api/v1/auth/me')).json()
  const made = await send(admin.page, 'post', '/teams', { name: `Pushed ${digits(5)}` })
  const { id } = await made.json()
  const roles = (await (await admin.page.request.get(`/api/v1/admin/teams/${id}/roles`)).json()).items
  expect(teams.length).toBeGreaterThan(0)
  expect((await send(admin.page, 'post', `/admin/teams/${id}/members`, { email: user.email, roleId: roles[0].id })).status()).toBe(200)
  const queued = async () => (await (await admin.page.request.get(`/api/v1/admin/deliveries?channel=push&q=team.member_added`)).json()).total
  await expect.poll(queued).toBeGreaterThan(0)

  // The service worker shows what a push service would deliver, and nothing leads out of the application.
  const session = await context.newCDPSession(page)
  const workers: { registrationId: string; scopeURL: string }[] = []
  session.on('ServiceWorker.workerRegistrationUpdated', (e) => workers.push(...e.registrations))
  await session.send('ServiceWorker.enable')
  await expect.poll(() => workers.length).toBeGreaterThan(0)
  const { registrationId, scopeURL } = workers[0]
  const shown = () =>
    page.evaluate(async () => (await (await navigator.serviceWorker.ready).getNotifications()).map((n) => [n.title, n.body, n.data.url]))
  // A message handed to a worker that is still starting is lost, so it is delivered until it shows. A repeat of the same
  // news replaces what it repeats.
  await expect(async () => {
    await session.send('ServiceWorker.deliverPushMessage', {
      origin: new URL(scopeURL).origin,
      registrationId,
      data: JSON.stringify({ id: 'n1', title: 'You were added', body: 'To a team.', link: 'https://elsewhere.example.com/' }),
    })
    await expect.poll(shown, { timeout: 2000 }).toEqual([['You were added', 'To a team.', `${new URL(page.url()).origin}/notifications`]])
  }).toPass({ timeout: 20_000 })

  await page.getByRole('button', { name: 'Turn off', exact: true }).click()
  await done(page, 'Notifications no longer show on this device.')
  expect((await (await page.request.get('/api/v1/notifications/push')).json()).devices).toEqual([])
  expect([...problems, ...admin.problems]).toEqual([])
  await Promise.all([admin.context.close(), context.close()])
})
