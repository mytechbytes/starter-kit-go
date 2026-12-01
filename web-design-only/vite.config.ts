/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, fileURLToPath(new URL('.', import.meta.url)), '')
  const api = env.VITE_API_URL ?? ''
  // An API on another address has to be allowed by the Content-Security-Policy.
  const elsewhere = /^https?:\/\//.test(api) ? ` ${new URL(api).origin}` : ''

  return {
    plugins: [react(), tailwindcss()],
    resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
    server: {
      port: 5175,
      // While developing, VITE_API_URL=/api with API_PROXY=http://localhost:8080 avoids cross-origin rules.
      proxy: api.startsWith('/') && env.API_PROXY ? { [api]: { target: env.API_PROXY, changeOrigin: true } } : undefined,
    },
    preview: {
      port: 4175,
      strictPort: true,
      // The template is built to run under a strict policy; `npm run e2e` checks the built files against this one.
      headers: {
        'Content-Security-Policy': `default-src 'self'; connect-src 'self'${elsewhere}; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'`,
      },
    },
    test: { environment: 'jsdom', setupFiles: './src/test/setup.ts', include: ['src/**/*.test.{ts,tsx}'] },
  }
})
