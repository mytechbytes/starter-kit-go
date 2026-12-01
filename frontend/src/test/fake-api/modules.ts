// Each module's part of the stand-in server, in its own folder (src/modules/<name>/test/fake.ts).
import type { Route } from './kit'

interface Part {
  routes: Route[]
  reset: () => void
}

const found = import.meta.glob<Part>('../../modules/*/test/fake.ts', { eager: true })

/** What the stand-in says the server is built with: the modules the application has. */
export const installed = Object.keys(import.meta.glob('../../modules/*/module.tsx')).map((path) => path.split('/').at(-2)!).sort()

export const moduleRoutes = Object.values(found).flatMap((part) => part.routes)
export const resetModules = () => Object.values(found).forEach((part) => part.reset())
