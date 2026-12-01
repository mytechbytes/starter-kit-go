// The check that a person is asking, in a real browser under the application's real security policy. Cloudflare is
// played here: its widget by a script served in its place, its checking by a server on this machine, which the
// application calls from its container. Run with `make e2e-captcha`.
import { type Page, expect, test } from '@playwright/test'
import { createServer } from 'node:http'

import { digits, messageTo, watch } from './helpers'

test.skip(!process.env.E2E_CAPTCHA, 'needs a stack with a CAPTCHA set up: run `make e2e-captcha`')

// As the Makefile sets them for the temporary stack.
const port = 5598
const keys = { site: 'e2e-site-key', secret: 'e2e-secret-key' }

/** A widget with a button where Cloudflare would decide. */
const widget = `window.turnstile = {
  render(box, options) {
    const button = document.createElement('button')
    button.type = 'button'
    button.textContent = 'I am a person'
    button.dataset.sitekey = options.sitekey
    button.onclick = () => options.callback('person:' + options.action)
    box.append(button)
    this.boxes.push(box)
    return String(this.boxes.length - 1)
  },
  reset() {},
  remove(id) { this.boxes[Number(id)].replaceChildren() },
  boxes: [],
}`

async function checker() {
  const checked: string[] = []
  const server = createServer((request, response) => {
    let body = ''
    request.on('data', (part) => (body += part))
    request.on('end', () => {
      const form = new URLSearchParams(body)
      const [word, action] = (form.get('response') ?? '').split(':')
      const success = form.get('secret') === keys.secret && word === 'person'
      checked.push(action)
      response.writeHead(200, { 'Content-Type': 'application/json' })
        .end(JSON.stringify(success ? { success, action, hostname: 'example.com' } : { success, 'error-codes': ['invalid-input-response'] }))
    })
  })
  await new Promise<void>((resolve) => server.listen(port, '0.0.0.0', resolve))
  return { server, checked }
}

const asCloudflare = (page: Page) =>
  page.route('https://challenges.cloudflare.com/**', (route) => route.fulfill({ contentType: 'application/javascript', body: widget }))

test('joining asks for a person, and so does signing in after several tries', async ({ page, request }) => {
  test.setTimeout(90_000)
  const cloudflare = await checker()
  try {
    const problems = await watch(page)
    await asCloudflare(page)
    const email = `e2e-person-${Date.now()}-${digits(4)}@example.com`
    const password = 'a first long password'
    await page.goto('/register')
    await page.getByLabel('First name').fill('Nia')
    await page.getByLabel('Last name').fill('Park')
    await page.getByLabel('Email').fill(email)
    await page.getByLabel('Password', { exact: true }).fill(password)
    await page.getByLabel('Password again', { exact: true }).fill(password)
    await page.getByRole('checkbox', { name: /I accept/ }).click()
    await page.getByRole('button', { name: 'Create account' }).click()
    await expect(page.getByText('Confirm that you are a person, then try again.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'I am a person' })).toHaveAttribute('data-sitekey', keys.site)
    await page.getByRole('button', { name: 'I am a person' }).click()
    await page.getByRole('button', { name: 'Create account' }).click()
    await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
    await messageTo(request, email, /#token=/)

    // Signing in is not asked about until it has failed a few times.
    await page.goto('/sign-in')
    await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'I am a person' })).toHaveCount(0)
    await page.getByLabel('Email').fill('owner@example.com')
    await page.getByLabel('Password', { exact: true }).fill('not the password')
    for (let i = 0; i < 3; i++) {
      await page.getByRole('button', { name: 'Sign in', exact: true }).click()
      await expect(page.getByText('Email or password is wrong.')).toBeVisible()
      await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeEnabled()
    }
    await page.getByRole('button', { name: 'Sign in', exact: true }).click()
    await expect(page.getByText('Confirm that you are a person, then try again.')).toBeVisible()
    await page.getByRole('button', { name: 'I am a person' }).click()
    await page.getByRole('button', { name: 'Sign in', exact: true }).click()
    await expect(page.getByText('Email or password is wrong.')).toBeVisible()
    expect(cloudflare.checked).toEqual(['register', 'sign_in'])
    // The only complaint a browser may make is of the refusals themselves.
    expect(problems).toEqual([])
  } finally {
    cloudflare.server.closeAllConnections()
    cloudflare.server.close()
  }
})
