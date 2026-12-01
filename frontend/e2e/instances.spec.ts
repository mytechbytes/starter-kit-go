// With two server instances (`make e2e-two`): the web server sends requests to both, and what the tests before this one
// did went through them. That they act as one is what every other test here then shows.
import { expect, test } from '@playwright/test'

const metricsAt = (process.env.E2E_METRICS_URL ?? '').split(',').filter(Boolean)

test('both instances answer requests', async ({ request }) => {
  test.skip(metricsAt.length < 2, 'one instance: run `make e2e-two`')
  for (let i = 0; i < 20; i++) expect((await request.get('/api/v1/features')).status()).toBe(200)
  for (const address of metricsAt) {
    const text = await (await request.get(address)).text()
    const answered = [...text.matchAll(/^starterkit_http_requests_total\{[^}]*route="\/api\/v1\/features"[^}]*\} (\d+)/gm)]
    expect(answered.reduce((sum, m) => sum + Number(m[1]), 0), address).toBeGreaterThan(0)
  }
})
