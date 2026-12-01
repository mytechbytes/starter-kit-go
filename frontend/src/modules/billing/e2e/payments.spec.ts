// Paying online and plan limits in the running application. A stand-in on this machine plays Razorpay: its page to pay
// on, its API, which the server calls from its container, and its signed news.
import { type Browser, type Page, expect, test } from '@playwright/test'
import { createHmac } from 'node:crypto'
import { type IncomingMessage, createServer } from 'node:http'

import { digits, signIn, watch } from '../../../../e2e/helpers'

const secret = () => process.env.SEED_PASSWORD!
test.skip(!process.env.SEED_PASSWORD, 'SEED_PASSWORD is not set: run `make e2e`')

const app = process.env.E2E_BASE_URL ?? 'http://localhost:5180'
// As the Makefile sets them for the temporary stack.
const port = 5599
const key = { id: 'rzp_test_stand_in', secret: 'stand-in-secret', hook: 'stand-in-hook-secret' }

interface Link {
  id: string
  amount: number
  currency: string
  reference_id: string
  callback_url: string
  status: string
  payments: { payment_id: string; amount: number; status: string }[]
}

const body = (request: IncomingMessage) =>
  new Promise<string>((resolve) => {
    const parts: Buffer[] = []
    request.on('data', (part: Buffer) => parts.push(part))
    request.on('end', () => resolve(Buffer.concat(parts).toString('utf8')))
  })

async function razorpay() {
  const links = new Map<string, Link>()
  const refunds: Record<string, unknown>[] = []
  const answers: number[] = []
  // Saved cards: the pages they are saved on, and the orders charged to them.
  const mandates = new Map<string, { id: string; status: string; payment_id: string; token: string }>()
  const orders = new Map<string, { amount: number; currency: string; payments: Record<string, unknown>[] }>()
  const forgotten: string[] = []
  /** Signed as Razorpay signs, and sent to the application. */
  const tell = async (event: string, payload: unknown) => {
    const sent = JSON.stringify({ entity: 'event', event, payload })
    const response = await fetch(`${app}/api/v1/billing/razorpay/callback`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Razorpay-Signature': createHmac('sha256', key.hook).update(sent).digest('hex') },
      body: sent,
    })
    answers.push(response.status)
  }
  const server = createServer(async (request, response) => {
    const url = new URL(request.url!, `http://localhost:${port}`)
    const [first, second, third, fourth] = url.pathname.split('/').filter(Boolean)
    const answer = (status: number, value: unknown) => response.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(value))
    const link = links.get(first === 'v1' ? third : second)

    // The page the payer sees.
    if (first === 'pay' && link) {
      response.writeHead(200, { 'Content-Type': 'text/html' })
        .end(`<h1>Stand-in checkout</h1><p>${link.currency} ${link.amount}</p><a href="/done/${link.id}">Pay now</a>`)
      return
    }
    if (first === 'done' && link) {
      const payment = `pay_${digits(10)}`
      link.status = 'paid'
      link.payments.push({ payment_id: payment, amount: link.amount, status: 'captured' })
      const news = {
        payment_link: { entity: { id: link.id, reference_id: link.reference_id } },
        payment: { entity: { id: payment, amount: link.amount, currency: link.currency, status: 'captured' } },
      }
      // Twice, as news may come.
      await tell('payment_link.paid', news)
      await tell('payment_link.paid', news)
      response.writeHead(303, { Location: `${link.callback_url}&razorpay_payment_id=${payment}&razorpay_payment_link_status=paid` }).end()
      return
    }

    const mandate = mandates.get(second)
    // The page a card is saved on.
    if (first === 'save' && mandate) {
      response.writeHead(200, { 'Content-Type': 'text/html' }).end(`<h1>Stand-in card page</h1><a href="/saved/${mandate.id}">Save this card</a>`)
      return
    }
    if (first === 'saved' && mandate) {
      Object.assign(mandate, { status: 'paid', payment_id: `pay_${digits(10)}`, token: `token_${digits(10)}` })
      await tell('invoice.paid', { invoice: { entity: { id: mandate.id } } })
      response.writeHead(200, { 'Content-Type': 'text/html' }).end('<h1>The card is saved</h1>')
      return
    }

    if (request.headers.authorization !== `Basic ${Buffer.from(`${key.id}:${key.secret}`).toString('base64')}`) return answer(401, {})
    const sent = await body(request)
    const input = sent ? JSON.parse(sent) : {}
    if (request.method === 'POST' && url.pathname === '/v1/payment_links') {
      const id = `plink_${digits(10)}`
      links.set(id, { ...input, id, status: 'created', payments: [] })
      return answer(200, { ...links.get(id), short_url: `http://localhost:${port}/pay/${id}` })
    }
    if (url.pathname === '/v1/subscription_registration/auth_links') {
      const id = `inv_${digits(10)}`
      mandates.set(id, { id, status: 'issued', payment_id: '', token: '' })
      return answer(200, { id, customer_id: `cust_${digits(10)}`, status: 'issued', short_url: `http://localhost:${port}/save/${id}` })
    }
    if (second === 'invoices' && mandates.has(third)) return answer(200, mandates.get(third))
    if (second === 'payments' && !fourth && third) return answer(200, { id: third, token_id: [...mandates.values()].find((m) => m.payment_id === third)?.token })
    if (second === 'customers') {
      const token = url.pathname.split('/').pop()!
      if (request.method === 'DELETE') {
        forgotten.push(token)
        return answer(200, { deleted: true })
      }
      return answer(200, { id: token, card: { network: 'Visa', last4: '1111' }, recurring_details: { status: 'confirmed' } })
    }
    if (request.method === 'POST' && url.pathname === '/v1/orders') {
      const id = `order_${digits(10)}`
      orders.set(id, { amount: input.amount, currency: input.currency, payments: [] })
      return answer(200, { id, status: 'created' })
    }
    if (url.pathname === '/v1/payments/create/recurring') {
      const order = orders.get(input.order_id)!
      const id = `pay_${digits(10)}`
      order.payments.push({ id, amount: order.amount, currency: order.currency, status: 'captured' })
      answer(200, { razorpay_payment_id: id })
      // The news follows a moment later, as it does.
      setTimeout(() => void tell('payment.captured', { payment: { entity: { id, order_id: input.order_id, status: 'captured' } } }), 500)
      return
    }
    if (second === 'orders' && fourth === 'payments') return answer(200, { items: orders.get(third)?.payments ?? [] })
    if (second === 'payment_links' && link) {
      if (fourth === 'cancel') link.status = 'cancelled'
      return answer(200, link)
    }
    if (second === 'payments' && fourth === 'refunds') return answer(200, { items: refunds.filter((r) => r.payment_id === third) })
    if (second === 'payments' && fourth === 'refund') {
      const refund = { id: `rfnd_${digits(10)}`, payment_id: third, receipt: input.receipt, amount: input.amount, currency: 'USD', status: 'processed' }
      refunds.push(refund)
      return answer(200, refund)
    }
    return answer(404, {})
  })
  await new Promise<void>((resolve) => server.listen(port, '0.0.0.0', resolve))
  return { server, answers, refunds, orders, forgotten }
}

async function as(browser: Browser, email: string) {
  const context = await browser.newContext()
  const page = await context.newPage()
  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, email, secret())
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  return { context, page, problems }
}

const send = (page: Page, path: string, data?: unknown) =>
  page.request.post(`/api/v1${path}`, { data, headers: { 'X-Requested-With': 'e2e', Origin: new URL(page.url()).origin } })

const dialog = (page: Page, name: string | RegExp) => page.getByRole('dialog', { name })
const fits = (page: Page) =>
  expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), { message: page.url() }).toBeLessThanOrEqual(0)

test('pay an invoice online, give some of it back, and stop at the plan’s limits', async ({ browser }) => {
  test.setTimeout(150_000)
  const provider = await razorpay()
  try {
    const admin = await as(browser, 'superadmin@example.com')
    const owner = await as(browser, 'owner@example.com')
    const name = `Paying ${digits(5)}`
    const team = (await (await send(owner.page, '/teams', { name })).json()).id as string
    const plan = await send(admin.page, '/admin/billing/plans', {
      code: `online-${digits(6)}`, name: 'Two seats', priceMinor: 4900, currency: 'USD', interval: 'month', active: true,
      limits: { members: 2, apiKeys: 0 },
    })
    expect(plan.status()).toBe(201)
    expect((await send(admin.page, '/admin/billing/subscriptions', { teamId: team, planId: (await plan.json()).id })).status()).toBe(201)

    // What the plan allows, and the refusal at its edge.
    await owner.page.goto(`/teams/${team}/billing`)
    await expect(owner.page.getByRole('group', { name: 'Members' })).toContainText('1 of 2')
    await expect(owner.page.getByRole('group', { name: 'API keys' })).toContainText('Full')
    const invite = (email: string) => send(owner.page, `/teams/${team}/invitations`, { email, roleId: '00000000-0000-7000-8000-000000000006' })
    expect((await invite(`second-${digits(6)}@example.com`)).status()).toBe(201)
    const third = await invite(`third-${digits(6)}@example.com`)
    expect(third.status()).toBe(409)
    expect((await third.json()).error.message).toBe("This team's plan has no room for another member.")

    // Pay on the provider's page and come back.
    await owner.page.goto(`/teams/${team}/billing/invoices`)
    await owner.page.getByRole('link', { name: /^INV-/ }).click()
    await owner.page.getByRole('button', { name: 'Pay online' }).click()
    await expect(owner.page.getByRole('heading', { name: 'Stand-in checkout' })).toBeVisible()
    await owner.page.getByRole('link', { name: 'Pay now' }).click()
    await expect(owner.page.getByText('Thank you. Your payment is received.')).toBeVisible()
    await expect(owner.page.getByRole('table', { name: 'Payments' }).getByRole('row')).toHaveCount(2)
    await expect(owner.page.getByText('Online payment', { exact: true })).toBeVisible()
    await expect(owner.page.getByRole('button', { name: 'Pay online' })).toHaveCount(0)
    expect(provider.answers).toEqual([204, 204])
    await owner.page.getByRole('button', { name: 'Close' }).click()
    await expect(owner.page).not.toHaveURL(/checkout/)
    const invoicePage = owner.page.url()

    // An administrator gives some back through the provider.
    const invoiceId = invoicePage.split('/').pop()!
    await admin.page.goto(`/admin/billing/invoices/${invoiceId}`)
    await admin.page.getByRole('button', { name: 'Actions for the payment of USD 49.00' }).click()
    await admin.page.getByRole('menuitem', { name: 'Refund online' }).click()
    await dialog(admin.page, 'Refund online').getByLabel('Amount (USD)').fill('9')
    await dialog(admin.page, 'Refund online').getByRole('button', { name: 'Refund', exact: true }).click()
    await expect(admin.page.getByText('Recorded USD 9.00 given back.')).toBeVisible()
    expect(provider.refunds).toHaveLength(1)
    await admin.page.goto('/admin/billing/settings')
    await expect(admin.page.getByText(`${app}/api/v1/billing/razorpay/callback`)).toBeVisible()

    // On a telephone, in Hindi and the dark: nothing pushes the page wider than the screen.
    await owner.page.setViewportSize({ width: 390, height: 844 })
    for (const path of [`/teams/${team}/billing`, invoicePage]) {
      await owner.page.goto(path)
      await expect(owner.page.getByRole('heading', { level: 1 })).toBeVisible()
      await expect(owner.page.locator('[data-slot="skeleton"]')).toHaveCount(0)
      await fits(owner.page)
    }
    await owner.page.getByRole('button', { name: 'Theme: System' }).click()
    await owner.page.getByRole('menuitemradio', { name: 'Dark' }).click()
    await owner.page.getByRole('button', { name: 'Language: English' }).click()
    await owner.page.getByRole('menuitemradio', { name: 'हिन्दी' }).click()
    await expect(owner.page.locator('html')).toHaveAttribute('lang', 'hi')
    await owner.page.goto(`/teams/${team}/billing`)
    await expect(owner.page.getByRole('heading', { name: 'आपके प्लान में क्या-क्या शामिल है' })).toBeVisible()
    await fits(owner.page)
    await owner.page.screenshot({ path: 'test-results/billing-phone-hindi.png', fullPage: true })
    await owner.page.getByRole('button', { name: 'भाषा: हिन्दी' }).click()
    await owner.page.getByRole('menuitemradio', { name: 'English' }).click()
    await expect(owner.page.locator('html')).toHaveAttribute('lang', 'en')
    expect([...admin.problems, ...owner.problems]).toEqual([])
    await Promise.all([admin.context.close(), owner.context.close()])
  } finally {
    provider.server.closeAllConnections()
    provider.server.close()
  }
})

/** Chooses from a drop-down by what it is called. */
async function pick(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label }).click()
  await page.getByRole('option', { name: option, exact: true }).click()
}

test('save a card, be charged with GST and a coupon, and get credit on changing plan', async ({ browser }) => {
  test.setTimeout(240_000)
  const provider = await razorpay()
  const admin = await as(browser, 'superadmin@example.com')
  const before = await (await admin.page.request.get('/api/v1/admin/billing/settings')).json()
  try {
    const owner = await as(browser, 'owner@example.com')
    const tag = digits(5)
    const team = (await (await send(owner.page, '/teams', { name: `Charged ${tag}` })).json()).id as string

    // GST, chosen on the settings page.
    await admin.page.goto('/admin/billing/settings')
    await pick(admin.page, 'How tax is worked out', 'India’s GST, by where the team is')
    await pick(admin.page, 'State you are registered in', '29 · Karnataka')
    await admin.page.getByLabel('Tax rate (%)').fill('18')
    await admin.page.getByLabel('SAC code').fill('998314')
    await admin.page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(admin.page.getByText('The billing settings are saved.')).toBeVisible()

    // A coupon.
    await admin.page.goto('/admin/billing/coupons')
    await admin.page.getByRole('button', { name: 'Add coupon' }).click()
    await dialog(admin.page, 'Add coupon').getByLabel('Code').fill(`E2E-${tag}`)
    await dialog(admin.page, 'Add coupon').getByLabel('How much').fill('50')
    await dialog(admin.page, 'Add coupon').getByRole('button', { name: 'Add coupon' }).click()
    await expect(admin.page.getByRole('group', { name: `E2E-${tag}` })).toContainText('50% off')

    // The team says who it is, and saves a card on the provider's page.
    await owner.page.goto(`/teams/${team}/billing`)
    await owner.page.getByRole('button', { name: 'Edit billing details' }).click()
    const details = dialog(owner.page, 'Billing details')
    await details.getByRole('combobox', { name: 'Country' }).click()
    await owner.page.getByRole('option', { name: 'India', exact: true }).click()
    await pick(owner.page, 'State', '27 · Maharashtra')
    await details.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(owner.page.getByText('Maharashtra, India')).toBeVisible()
    await owner.page.getByRole('button', { name: 'Save a card' }).click()
    await dialog(owner.page, 'Save a card').getByLabel('Mobile number').fill('9800000042')
    await dialog(owner.page, 'Save a card').getByRole('button', { name: 'Continue' }).click()
    await owner.page.getByRole('link', { name: 'Save this card' }).click()
    await expect(owner.page.getByRole('heading', { name: 'The card is saved' })).toBeVisible()
    await owner.page.goto(`/teams/${team}/billing`)
    await expect(owner.page.getByRole('group', { name: 'Visa •••• 1111' })).toContainText('Up to INR 15,000.00 at a time.')

    // Put on a plan with the coupon: the invoice carries IGST, and the worker charges the card.
    const plan = async (name: string, priceMinor: number) =>
      (await (await send(admin.page, '/admin/billing/plans', { code: `${name.toLowerCase()}-${tag}`, name, priceMinor, currency: 'INR', interval: 'month', active: true })).json()).id
    const first = await plan('Charged', 100000)
    expect((await send(admin.page, '/admin/billing/subscriptions', { teamId: team, planId: first, couponCode: `E2E-${tag}` })).status()).toBe(201)
    await owner.page.goto(`/teams/${team}/billing/invoices`)
    await owner.page.getByRole('link', { name: /^INV-/ }).click()
    const lines = owner.page.getByRole('table', { name: 'Lines' })
    await expect(lines).toContainText(`Discount (Coupon E2E-${tag})`)
    await expect(lines.getByRole('row', { name: /IGST 18%/ })).toContainText('INR 90.00')
    const invoicePage = owner.page.url()
    await expect
      .poll(async () => (await (await owner.page.request.get(`/api/v1/teams/${team}/billing/invoices/${invoicePage.split('/').pop()}`)).json()).status,
        { timeout: 100_000, intervals: [2_000] })
      .toBe('paid')
    await owner.page.reload()
    await expect(owner.page.getByText('Online payment', { exact: true })).toBeVisible()

    // A cheaper plan: what was paid becomes credit, on a credit note that can be kept.
    expect((await send(admin.page, '/admin/billing/subscriptions', { teamId: team, planId: await plan('Smaller', 10000) })).status()).toBe(201)
    await owner.page.reload()
    const credit = owner.page.getByRole('region', { name: 'Credit' })
    await expect(credit).toContainText(/Credit note CN-/)
    await expect(credit).toContainText('kept as credit')
    const waiting = owner.page.waitForEvent('download')
    await credit.getByRole('button', { name: 'Download' }).click()
    expect((await waiting).suggestedFilename()).toMatch(/^CN-.*\.pdf$/)
    await owner.page.setViewportSize({ width: 390, height: 844 })
    await expect(credit).toBeVisible()
    await fits(owner.page)
    await owner.page.goto(`/teams/${team}/billing`)
    await expect(owner.page.getByText(/Credit to use on later invoices: INR/)).toBeVisible()
    await fits(owner.page)

    // Stopping has the provider forget the card.
    await owner.page.getByRole('group', { name: 'Visa •••• 1111' }).getByRole('button', { name: 'Stop' }).click()
    await owner.page.getByRole('alertdialog').getByRole('button', { name: 'Stop' }).click()
    await expect(owner.page.getByText('Automatic payment is off.')).toBeVisible()
    await expect.poll(() => provider.forgotten.length).toBeGreaterThan(0)
    expect([...admin.problems, ...owner.problems]).toEqual([])
    await owner.context.close()
  } finally {
    // Other tests bill as the installation did before.
    await admin.page.request.put('/api/v1/admin/billing/settings', {
      data: { currency: before.currency, dueDays: before.dueDays, tax: before.tax, seller: before.seller, freeLimits: before.freeLimits },
      headers: { 'X-Requested-With': 'e2e', Origin: new URL(admin.page.url()).origin },
    })
    await admin.context.close()
    provider.server.closeAllConnections()
    provider.server.close()
  }
})
