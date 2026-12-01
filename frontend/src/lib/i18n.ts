import { Fragment, type ReactNode, createElement } from 'react'

// The words on the screens, in the reader's language. A text is written in English where it is used and is its own key:
// tr('Sign in'). What changes inside it is named: tr('Invited {name}.', { name }). The wording of other languages comes
// from the server (app/worded.tsx), where administrators change it; a text without one shows in English.

let language = 'en'
let words: Record<string, string> = {}

const rightToLeft = ['ar', 'fa', 'he', 'ur']

/** Shows texts in this language from now on. */
export function setWording(next: string, messages: Record<string, string>) {
  language = next
  words = messages
  document.documentElement.lang = next
  document.documentElement.dir = rightToLeft.includes(next.split('-')[0]) ? 'rtl' : 'ltr'
}

export const currentLanguage = () => language

/** What dates and numbers are written like. */
export const locale = () => (language === 'en' ? 'en-US' : language)

/** A text in the reader's language, with the names in braces filled in. */
export function tr(text: string, values?: Record<string, string | number>): string {
  const found = words[text] ?? text
  return values ? found.replace(/\{([A-Za-z][A-Za-z0-9]*)\}/g, (whole, name: string) => (name in values ? String(values[name]) : whole)) : found
}

/**
 * Marks a text that is kept now and shown later, such as in a list made before the language is known. Show it with tr().
 */
export const msg = (text: string) => text

/** tr() for a sentence with parts that are more than text, such as a link or a name in bold. */
export function trx(text: string, parts: Record<string, ReactNode>): ReactNode {
  return (words[text] ?? text).split(/(\{[A-Za-z][A-Za-z0-9]*\})/).map((piece, i) => {
    const name = /^\{(.+)\}$/.exec(piece)?.[1]
    return createElement(Fragment, { key: i }, name !== undefined && name in parts ? parts[name] : piece)
  })
}
