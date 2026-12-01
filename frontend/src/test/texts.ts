// The texts of the screens, read from their source: what tr(), trx() and msg() are given, and the words count() adds.
import type { parse as Parse } from '@babel/parser'

const sources = import.meta.glob<string>(['../**/*.{ts,tsx}', '!./**', '!../modules/*/test/**', '!../modules/*/e2e/**'], { query: '?raw', import: 'default', eager: true })

interface Node { type: string; [key: string]: unknown }

export function screenKeys(parse: typeof Parse) {
  const keys = new Set<string>()
  const text = (node: unknown) => ((node as Node | undefined)?.type === 'StringLiteral' ? ((node as Node).value as string) : undefined)
  const visit = (value: unknown) => {
    if (Array.isArray(value)) return value.forEach(visit)
    if (!value || typeof value !== 'object') return
    const node = value as Node
    const callee = node.callee as Node | undefined
    if (node.type === 'CallExpression' && callee?.type === 'Identifier') {
      const [first, one, many] = node.arguments as unknown[]
      if (['tr', 'msg', 'trx'].includes(callee.name as string)) {
        const key = text(first)
        if (key !== undefined) keys.add(key)
      }
      if (callee.name === 'count' && text(one) !== undefined) {
        keys.add(text(one)!)
        keys.add(text(many) ?? `${text(one)}s`)
      }
    }
    Object.entries(node).forEach(([key, child]) => key !== 'loc' && visit(child))
  }
  for (const source of Object.values(sources)) visit(parse(source, { sourceType: 'module', plugins: ['typescript', 'jsx'] }).program)
  return keys
}

/** Calls of tr() or trx() that run when a file is first read, before the reader's language is known. */
export function tooEarly(parse: typeof Parse) {
  const found: string[] = []
  for (const [path, source] of Object.entries(sources)) {
    const visit = (value: unknown) => {
      if (Array.isArray(value)) return value.forEach(visit)
      if (!value || typeof value !== 'object') return
      const node = value as Node
      if (/Function|ClassMethod/.test(node.type)) return
      const callee = node.callee as Node | undefined
      if (node.type === 'CallExpression' && ['tr', 'trx'].includes(callee?.name as string)) {
        found.push(`${path}:${(node.loc as { start: { line: number } }).start.line}`)
      }
      Object.entries(node).forEach(([key, child]) => key !== 'loc' && visit(child))
    }
    visit(parse(source, { sourceType: 'module', plugins: ['typescript', 'jsx'] }).program)
  }
  return found
}

/** Attributes whose text is never read by a person. */
const unread = /^(className|class|to|href|src|d|key|id|type|variant|size|name|autoComplete|inputMode|accept|rel|target|viewBox|fill|stroke|side|align)$/
const classes = /(^|\s)(flex|grid|gap-|p[xytblr]?-\d|text-|bg-|border|rounded|size-|min-w|max-w|w-|h-|items-|justify-|font-|sm:|md:|lg:|hover:)/

/**
 * Sentences written into a screen without being looked up: they would stay English in every language. A sentence is a
 * string that starts with a capital and ends a sentence, or a template that joins words to values.
 */
export function unworded(parse: typeof Parse) {
  const found: string[] = []
  for (const [path, source] of Object.entries(sources)) {
    // The library's own components, and the page that shows the colours to developers.
    if (/\/components\/ui\/|\/features\/theme\//.test(path)) continue
    const visit = (value: unknown) => {
      if (Array.isArray(value)) return value.forEach(visit)
      if (!value || typeof value !== 'object') return
      const node = value as Node
      const callee = node.callee as (Node & { name?: string; object?: { name?: string } }) | undefined
      if (node.type === 'CallExpression' || node.type === 'NewExpression') {
        // What is looked up, and what only developers read.
        if (['tr', 'msg', 'trx', 'count', 'cn', 'cva', 'Error'].includes(callee?.name ?? '')) {
          return (node.arguments as unknown[]).slice(1).forEach(visit)
        }
        if (callee?.object?.name === 'console') return
      }
      if (node.type === 'JSXAttribute' && unread.test((node.name as { name: string }).name)) return
      let text: string | undefined
      let sentence = false
      if (node.type === 'StringLiteral') {
        text = node.value as string
        sentence = /^[A-Z].*\s.*[.?!]$/.test(text)
      }
      if (node.type === 'TemplateLiteral') {
        text = (node.quasis as { value: { cooked: string } }[]).map((q) => q.value.cooked).join('{}')
        sentence = /(\{\} [a-z]{3,}|[A-Za-z]{3,} \{\})/.test(text) && !classes.test(text)
      }
      if (sentence) found.push(`${path}:${(node.loc as { start: { line: number } }).start.line}: ${text}`)
      Object.entries(node).forEach(([key, child]) => key !== 'loc' && visit(child))
    }
    visit(parse(source, { sourceType: 'module', plugins: ['typescript', 'jsx'] }).program)
  }
  return found
}
