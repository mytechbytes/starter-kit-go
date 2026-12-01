// Browser tests of the built template, with the demo data, served with a strict Content-Security-Policy. They use the
// Google Chrome already installed, so nothing is downloaded.
import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  reporter: 'list',
  workers: 1,
  use: { baseURL: 'http://localhost:4175', channel: 'chrome' },
  webServer: {
    command: 'npm run build && npm run preview',
    url: 'http://localhost:4175',
    reuseExistingServer: false,
    timeout: 120_000,
    env: { VITE_API_URL: '' }, // always the demo, whatever .env says
  },
})
