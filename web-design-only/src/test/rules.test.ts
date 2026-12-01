// Rules the whole template keeps, checked on its source.
import { describe, expect, it } from 'vitest'

const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!./**'], { query: '?raw', import: 'default', eager: true })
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
    expect(offending(/from ['"]@base-ui\//, (path) => path.startsWith('../components/ui/') || path === '../main.tsx')).toEqual([])
  })

  it('asks for data only through src/api', () => {
    expect(offending(/(?<![.\w])fetch\(|new XMLHttpRequest|from ['"]axios/, (path) => path.startsWith('../api/'))).toEqual([])
    expect(offending(/from ['"]@\/api\/(mock|transport)/, (path) => path.startsWith('../api/'))).toEqual([])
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
