// Shared by the browser tests: watching for problems, and reading what the application sent.
import { type APIRequestContext, type Browser, type Page, expect } from '@playwright/test'
import { createHmac } from 'node:crypto'
import { existsSync, readFileSync, readdirSync } from 'node:fs'

/** Collects what a real browser would complain about, the Content-Security-Policy included. */
export async function watch(page: Page) {
  const problems: string[] = []
  await page.exposeFunction('reportProblem', (what: string) => problems.push(what))
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) => {
      void (window as unknown as { reportProblem: (s: string) => void }).reportProblem(`${e.violatedDirective} ${e.blockedURI}`)
    })
  })
  page.on('pageerror', (error) => problems.push(error.message))
  // The browser itself reports each refused request; asking who is signed in is refused for a visitor.
  page.on('console', (message) => message.type() === 'error' && !message.text().startsWith('Failed to load resource') && problems.push(message.text()))
  return problems
}

const mailbox = process.env.E2E_MAILPIT_URL ?? 'http://localhost:8025'

/** Waits for the newest message to an address that holds `wanted`, and returns the match. */
export async function messageTo(request: APIRequestContext, address: string, wanted: RegExp) {
  let found: RegExpMatchArray | null = null
  await expect
    .poll(
      async () => {
        const search = await (await request.get(`${mailbox}/api/v1/search`, { params: { query: `to:"${address}"` } })).json()
        for (const { ID } of search.messages ?? []) {
          const { Text } = await (await request.get(`${mailbox}/api/v1/message/${ID}`)).json()
          found = String(Text).match(wanted)
          if (found) return true
        }
        return false
      },
      { message: `a message to ${address}`, timeout: 30_000 },
    )
    .toBe(true)
  return found!
}

export const digits = (n: number) => Array.from({ length: n }, () => Math.floor(Math.random() * 10)).join('')

export async function signOut(page: Page) {
  await page.getByRole('button', { name: /^Account of/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  // Someone who left on purpose is not brought back to where they were.
  await expect(page).toHaveURL(/\/sign-in$/)
}

/** Signs in from the sign-in page, in either language. */
export async function signIn(page: Page, email: string, secret: string) {
  await page.getByLabel(/^(Email|ईमेल)$/).fill(email)
  await page.getByLabel(/^(Password|पासवर्ड)$/).fill(secret)
  await page.getByRole('button', { name: /^(Sign in|साइन इन करें)$/ }).click()
}

export const emailedLink = /https?:\/\/\S+#token=[A-Za-z0-9_-]+/

/** Registers a new person by email and confirms the address, leaving them signed in on their profile. */
export async function join(page: Page, request: APIRequestContext, password: string) {
  const email = `e2e-${Date.now()}-${digits(4)}@example.com`
  await page.goto('/register')
  await page.getByLabel('First name').fill('Nia')
  await page.getByLabel('Last name').fill('Park')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByLabel('Password again', { exact: true }).fill(password)
  await page.getByRole('checkbox', { name: /I accept/ }).click()
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
  await page.goto((await messageTo(request, email, emailedLink))[0])
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Confirm and sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Nia Park' })).toBeVisible()
  return email
}

/** What an authenticator app shows for a base32 key, `ahead` periods of 30 seconds from now (RFC 6238). */
export function appCode(key: string, ahead = 0) {
  const bits = [...key.replace(/=+$/, '')].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('')
  const secret = Buffer.from(bits.match(/.{8}/g)!.map((byte) => parseInt(byte, 2)))
  const step = Buffer.alloc(8)
  step.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 1000 / 30) + ahead))
  const mac = createHmac('sha1', secret).update(step).digest()
  const at = mac[mac.length - 1] & 0x0f
  return String((mac.readUInt32BE(at) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

/** A browser of someone's own, signed in with the sample accounts' password. */
export async function as(browser: Browser, email: string) {
  const context = await browser.newContext()
  const page = await context.newPage()
  const problems = await watch(page)
  await page.goto('/sign-in')
  await signIn(page, email, process.env.SEED_PASSWORD!)
  await expect(page.getByRole('button', { name: /^Account of/ })).toBeVisible()
  return { context, page, problems }
}

/** Asks the server something as the page's browser does. */
export const send = (page: Page, method: 'post' | 'put' | 'delete', path: string, data?: unknown) =>
  page.request[method](`/api/v1${path}`, { data, headers: { 'X-Requested-With': 'e2e', Origin: new URL(page.url()).origin } })

export const dialog = (page: Page, name: string | RegExp) => page.getByRole('dialog', { name })
export const done = async (page: Page, text: string | RegExp) => expect(page.getByText(text).first()).toBeVisible()

export async function act(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

/** The pages the modules present add, as each lists them in src/modules/<name>/e2e/pages.json. */
export function modulePages(whose: 'administration' | 'team' | 'records') {
  const modules = new URL('../src/modules/', import.meta.url)
  if (!existsSync(modules)) return []
  return readdirSync(modules).flatMap((name) => {
    const list = new URL(`${name}/e2e/pages.json`, modules)
    return existsSync(list) ? ((JSON.parse(readFileSync(list, 'utf8')) as Record<string, string[]>)[whose] ?? []) : []
  })
}

/** Whether the screens are built with a module. */
export const hasModule = (name: string) => existsSync(new URL(`../src/modules/${name}`, import.meta.url))
