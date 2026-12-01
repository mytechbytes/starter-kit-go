// Rules the whole template keeps, checked on its source.
import { describe, expect, it } from 'vitest'

const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!./**', '!../modules/*/test/**', '!../modules/*/e2e/**'], { query: '?raw', import: 'default', eager: true })
// Comments may speak of what the code must not do.
const files = Object.entries(sources).map(([path, text]) => [path, text.replace(/\/\*[\s\S]*?\*\/|^\s*\/\/.*$/gm, '')] as const)
const offending = (pattern: RegExp, allowed: (path: string) => boolean = () => false) =>
  files.filter(([path, text]) => !allowed(path) && pattern.test(text)).map(([path]) => path)

describe('the template', () => {
  it('finds the source', () => expect(files.length).toBeGreaterThan(30))

  it('stands on its own: nothing is imported from outside src', () => {
    expect(offending(/from ['"](\.\.\/){3,}/)).toEqual([])
  })

  it('brings in no second component or icon library', () => {
    expect(offending(/from ['"](@radix-ui|radix-ui|@headlessui|@heroicons|sonner|next-themes|cn)[/'"]/)).toEqual([])
  })

  it('uses the primitives only through components/ui', () => {
    expect(offending(/from ['"]@base-ui\//, (path) => path.startsWith('../components/ui/') || path === '../app/providers.tsx')).toEqual([])
  })

  it('asks for data only through src/api', () => {
    expect(offending(/(?<![.\w])fetch\(|new XMLHttpRequest|from ['"]axios/, (path) => path.startsWith('../api/'))).toEqual([])
    expect(offending(/from ['"]@\/api\/transport/, (path) => path.startsWith('../api/'))).toEqual([])
  })

  it('never builds the tests or their stand-in server into the application', () => {
    expect(offending(/from ['"](@\/test\/|\.\.?\/(\.\.\/)?test\/)/)).toEqual([])
    expect(offending(/from ['"]\.\/(test|e2e)\//)).toEqual([])
  })

  it('keeps no sign-in where scripts can read it', () => {
    expect(offending(/sessionStorage|\bAuthorization\b|Bearer /)).toEqual([])
  })

  it('writes dates only through lib/format, which knows the reader’s time zone', () => {
    // The chart component writes plain numbers; the list of time zones and countries is not a date.
    expect(offending(/toLocale(Date|Time)?String\(|Intl\.DateTimeFormat/, (path) => path === '../lib/format.ts' || path === '../components/ui/chart.tsx')).toEqual([])
  })

  it('names colours only in theme.css (the theme page prints their codes)', () => {
    // The chart component matches the colours Recharts puts on its own parts.
    expect(offending(/#[0-9a-fA-F]{6}\b/, (path) => path === '../features/theme/theme-page.tsx' || path === '../components/ui/chart.tsx')).toEqual([])
  })

  it('takes Zod from lib/zod, which sets it up first', () => {
    expect(offending(/import (?!type )[^\n]*from ['"]zod['"]/, (path) => path === '../lib/zod.ts')).toEqual([])
  })

  it('adds nothing a strict Content-Security-Policy would refuse', () => {
    expect(offending(/<style[\s>]|dangerouslySetInnerHTML|new Function\(|\beval\(/)).toEqual([])
  })
})

// The optional modules (docs/MODULES.md), each with the files that are it, and the other modules it needs.
// A module in src/modules/<name>/ is one by being there; those not moved yet are listed where they are.
const modules: Record<string, { at: string[]; needs?: string[] }> = {
  ...Object.fromEntries(
    Object.keys(sources)
      .flatMap((path) => path.match(/^\.\.\/modules\/([^/]+)\//)?.[1] ?? [])
      .map((name) => [name, { at: [`modules/${name}/`] }]),
  ),
}

// The files that use a module though they are not part of it. The list only gets shorter: a file that no longer does
// must be taken off.
const stillNaming: string[] = []

const moduleOf = (path: string) => Object.keys(modules).find((name) => modules[name].at.some((at) => path.startsWith(at)))

/** Where an import leads, from src: "features/billing/model" for "@/features/billing/model" or "./model" beside it. */
function target(from: string, imported: string) {
  if (imported.startsWith('@/')) return imported.slice(2)
  return imported.startsWith('.') ? new URL(imported, `file:///src/${from}`).pathname.replace('/src/', '') : undefined
}

describe('the optional modules', () => {
  it('are named only by themselves, so that each can be taken out', () => {
    const naming = files
      .map(([path, text]) => [path.replace('../', ''), text] as const)
      .filter(([path, text]) => {
        const own = moduleOf(path)
        return [...text.matchAll(/(?:from|import)\s*\(?\s*['"]([^'"]+)['"]/g)].some(([, imported]) => {
          const used = moduleOf(target(path, imported) ?? '')
          return used !== undefined && used !== own && !modules[own ?? '']?.needs?.includes(used)
        })
      })
      .map(([path]) => path)
    // A file that went with its module is not missed.
    expect(naming.sort()).toEqual(stillNaming.filter((path) => files.some(([found]) => found === `../${path}`)))
  })
})
