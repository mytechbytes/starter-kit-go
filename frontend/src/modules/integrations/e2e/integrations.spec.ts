// API keys and webhooks in the running application: a program works with a key made on screen, and a receiver on this
// machine is sent signed messages by the worker.
import { type Page, expect, test } from '@playwright/test'
import { createHmac } from 'node:crypto'
import { type IncomingHttpHeaders, createServer } from 'node:http'
import type { AddressInfo } from 'node:net'

import { digits, signIn, watch } from '../../../../e2e/helpers'

const secret = () => process.env.SEED_PASSWORD!
test.skip(!process.env.SEED_PASSWORD, 'SEED_PASSWORD is not set: run `make e2e`')

const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })

/** A system of the team's own, listening where the worker, in its container, can reach it. */
async function receiver() {
  const got: { headers: IncomingHttpHeaders; body: string }[] = []
  const server = createServer((request, response) => {
    const parts: Buffer[] = []
    request.on('data', (part: Buffer) => parts.push(part))
    request.on('end', () => {
      got.push({ headers: request.headers, body: Buffer.concat(parts).toString('utf8') })
      response.writeHead(204).end()
    })
  })
  await new Promise<void>((resolve) => server.listen(0, '0.0.0.0', resolve))
  return { got, server, address: `http://host.docker.internal:${(server.address() as AddressInfo).port}/hooks` }
}

/** What a receiver does with a message, as docs/INTEGRATIONS.md says. */
function signedWith(signingSecret: string, header: string, body: string) {
  const { t, v1 } = Object.fromEntries(header.split(',').map((part) => part.split('=')))
  return Math.abs(Date.now() / 1000 - Number(t)) < 300 && createHmac('sha256', signingSecret).update(`${t}.${body}`).digest('hex') === v1
}

const fits = (page: Page) =>
  expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), { message: page.url() }).toBeLessThanOrEqual(0)

test('a program with a key, and a receiver of webhooks', async ({ page, request }) => {
  test.setTimeout(150_000)
  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, 'owner@example.com', secret())
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  const send = (path: string, data: unknown) =>
    page.request.post(`/api/v1${path}`, { data, headers: { 'X-Requested-With': 'e2e', Origin: new URL(page.url()).origin } })
  const make = async (name: string) => (await (await send('/teams', { name })).json()).id as string
  const team = await make(`Programs ${digits(5)}`)
  const other = await make(`Elsewhere ${digits(5)}`)

  // A key, made on screen and shown once.
  await page.goto(`/teams/${team}/api-keys`)
  await page.getByRole('button', { name: 'Create API key' }).click()
  const form = dialog(page, 'Create API key')
  await form.getByLabel('Name').fill('Nightly sync')
  await form.getByRole('checkbox', { name: 'View members and invitations' }).click()
  await form.getByLabel('Current password', { exact: true }).fill(secret())
  await form.getByRole('button', { name: 'Create key' }).click()
  const shown = dialog(page, 'Your new API key')
  const key = (await shown.getByLabel('Your new API key').textContent())!
  expect(key).toMatch(/^sk_/)
  await shown.getByRole('button', { name: 'I have saved it' }).click()
  await expect(page.getByText(key)).toHaveCount(0)

  // The program has no sign-in: only its key, and only what the key allows, in its own team.
  const asProgram = (path: string) => request.get(`/api/v1${path}`, { headers: { Authorization: `Bearer ${key}` } })
  expect((await asProgram(`/teams/${team}/members`)).status()).toBe(200)
  expect((await asProgram(`/teams/${team}/billing/invoices`)).status()).toBe(403)
  expect((await asProgram(`/teams/${other}/members`)).status()).toBe(404)
  expect((await asProgram('/auth/me')).status()).toBe(403)
  const renamed = await request.patch(`/api/v1/teams/${team}`, { headers: { Authorization: `Bearer ${key}` }, data: { name: 'Taken', description: '', invitationDays: 7 } })
  expect(renamed.status()).toBe(403)
  await page.reload()
  await expect(page.getByRole('group', { name: 'Nightly sync' }).getByText(/Last used/)).toBeVisible()

  // A webhook to a receiver, which can tell that the messages are ours.
  const { got, server, address } = await receiver()
  try {
    await page.getByRole('link', { name: 'Webhooks' }).click()
    await page.getByRole('button', { name: 'Add webhook' }).click()
    const adding = dialog(page, 'Add webhook')
    await adding.getByLabel('Address').fill(address)
    await adding.getByLabel('Description').fill('Warehouse')
    await adding.getByRole('checkbox', { name: /Team details changed/ }).click()
    await adding.getByLabel('Current password', { exact: true }).fill(secret())
    await adding.getByRole('button', { name: 'Add', exact: true }).click()
    const secretShown = dialog(page, 'Signing secret')
    const signing = (await secretShown.getByLabel('Signing secret').textContent())!
    await secretShown.getByRole('button', { name: 'I have saved it' }).click()

    await page.getByRole('link', { name: 'View Warehouse' }).click()
    await page.getByRole('button', { name: 'Send a test' }).click()
    await expect.poll(() => got.length, { timeout: 20_000 }).toBe(1)
    const changed = await page.request.patch(`/api/v1/teams/${team}`, {
      data: { name: 'Renamed', description: '', invitationDays: 7 },
      headers: { 'X-Requested-With': 'e2e', Origin: new URL(page.url()).origin },
    })
    expect(changed.ok()).toBe(true)
    await expect.poll(() => got.length, { timeout: 20_000 }).toBe(2)
    expect(got.map((m) => m.headers['webhook-event'])).toEqual(['webhook.ping', 'team.updated'])
    for (const message of got) {
      const header = String(message.headers['webhook-signature'])
      expect(signedWith(signing, header, message.body)).toBe(true)
      expect(signedWith(signing, header, `${message.body} `)).toBe(false)
    }
    expect(JSON.parse(got[1].body)).toMatchObject({ type: 'team.updated', teamId: team })

    await page.reload()
    await expect(page.getByRole('cell', { name: 'Delivered' })).toHaveCount(2)
  } finally {
    server.close()
  }

  // On a telephone, in the dark, in Hindi: nothing pushes the page wider than the screen.
  await page.setViewportSize({ width: 390, height: 844 })
  const webhookPage = page.url()
  for (const path of [`/teams/${team}/api-keys`, `/teams/${team}/webhooks`, webhookPage]) {
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.locator('[data-slot="skeleton"]')).toHaveCount(0)
    await fits(page)
    // The row of sections scrolls, to where one is.
    await expect(page.getByRole('navigation', { name: 'Team sections' }).locator('[aria-current="page"]')).toBeInViewport({ ratio: 0.99 })
  }
  await page.getByRole('button', { name: 'Theme: System' }).click()
  await page.getByRole('menuitemradio', { name: 'Dark' }).click()
  await page.getByRole('button', { name: 'Language: English' }).click()
  await page.getByRole('menuitemradio', { name: 'हिन्दी' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'hi')
  await expect(page.getByRole('heading', { name: 'भेजे गए संदेश' })).toBeVisible()
  await fits(page)
  await page.screenshot({ path: 'test-results/webhook-phone-hindi.png', fullPage: true })
  await page.goto(`/teams/${team}/api-keys`)
  await expect(page.getByRole('group', { name: 'Nightly sync' })).toBeVisible()
  await fits(page)
  await page.screenshot({ path: 'test-results/keys-phone-hindi.png', fullPage: true })
  await page.getByRole('button', { name: 'भाषा: हिन्दी' }).click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  expect(problems).toEqual([])
})
