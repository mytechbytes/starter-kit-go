/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { type Plugin, defineConfig, loadEnv } from 'vite'

// The tests' stand-in server answers with the wording a real server ships: the core's, and that of each module the
// screens have. WORDING_DIR names the folder of the core's wording of the server being worked on; without it, that of
// the first server listed here that there is.
const folder = (path: string) => fileURLToPath(new URL(path, import.meta.url))
const servers = [
  { core: folder('../backend-go/internal/modules/translations/catalogue'), module: (name: string) => folder(`../backend-go/internal/modules/${name}/words`) },
]
const server = process.env.WORDING_DIR
  ? { core: resolve(process.env.WORDING_DIR), module: servers.find((s) => s.core === resolve(process.env.WORDING_DIR!))?.module }
  : servers.find((s) => existsSync(s.core))

/** "@wording/web.hi.json" is that file of the core's, with the modules' own put in. */
function wording(): Plugin {
  const asked = '@wording/'
  return {
    name: 'wording',
    enforce: 'pre',
    resolveId: (id) => (id.startsWith(asked) ? `\0wording:${id.slice(asked.length).replace(/\.json$/, '')}` : undefined),
    load(id) {
      if (!id.startsWith('\0wording:') || !server) return
      const file = `${id.slice('\0wording:'.length)}.json`
      const modules = folder('./src/modules')
      const names = existsSync(modules) ? readdirSync(modules).sort() : []
      const files = [join(server.core, file), ...names.flatMap((name) => (server.module ? [join(server.module(name), file)] : []))]
      const words = files.filter(existsSync).map((path) => {
        this.addWatchFile(path)
        return JSON.parse(readFileSync(path, 'utf8')) as Record<string, string>
      })
      return `export default ${JSON.stringify(Object.assign({}, ...words))}`
    },
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, fileURLToPath(new URL('.', import.meta.url)), '')
  // The API stays on the application's own address: this passes it on, as the web server does in production.
  const proxy = { '/api': { target: env.API_PROXY || 'http://localhost:8090' } }

  return {
    plugins: [wording(), react(), tailwindcss()],
    resolve: { alias: { '@': folder('./src') } },
    // The server's APP_ORIGIN names this address, so another port would have its changes refused.
    server: { port: 5180, strictPort: true, proxy },
    preview: { port: 5180, strictPort: true, proxy },
    test: {
      environment: 'jsdom', setupFiles: './src/test/setup.ts', include: ['src/**/*.test.{ts,tsx}'], testTimeout: 30_000,
      // What the tests run through, of the application's own screens: not the tests, nor the library's components.
      coverage: {
        provider: 'v8', include: ['src/**/*.{ts,tsx}'], exclude: ['src/test/**', 'src/modules/*/test/**', 'src/modules/*/e2e/**', 'src/components/ui/**'],
        reporter: ['text', 'html'], reportsDirectory: './coverage',
      },
    },
  }
})
