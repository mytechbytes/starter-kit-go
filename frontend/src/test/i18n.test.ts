// Every text the screens show can be translated, and has its Hindi.
import { parse } from '@babel/parser'
import { describe, expect, it } from 'vitest'

import hindi from '@wording/web.hi.json'
import { screenKeys, tooEarly, unworded } from './texts'

const words = hindi as Record<string, string>
const names = (text: string) => [...new Set(text.match(/\{[A-Za-z][A-Za-z0-9]*\}/g) ?? [])].sort()

describe('the wording', () => {
  const keys = screenKeys(parse)

  it('finds the texts', () => expect(keys.size).toBeGreaterThan(900))

  it('is looked up when a screen is drawn, not when its file is read', () => {
    expect(tooEarly(parse)).toEqual([])
  })

  it('is looked up, not written into the screens', () => {
    expect(unworded(parse)).toEqual([])
  })

  it('has Hindi for every text the screens show', () => {
    expect([...keys].filter((key) => !words[key])).toEqual([])
  })

  it('holds no Hindi for a text the screens no longer show', () => {
    expect(Object.keys(words).filter((key) => !keys.has(key))).toEqual([])
  })

  it('fills in the same names in both languages', () => {
    expect(Object.entries(words).filter(([key, value]) => names(key).join() !== names(value).join())).toEqual([])
  })
})
