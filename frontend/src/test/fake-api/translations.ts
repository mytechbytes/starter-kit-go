// Languages and wording as the server keeps them: the shipped catalogue with changes over it.
import mobileEn from '@wording/mobile.en.json'
import mobileHi from '@wording/mobile.hi.json'
import serverHi from '@wording/server.hi.json'
import webHi from '@wording/web.hi.json'

import { type Context, done, invalid, ok, refuse } from './kit'
import { queryList } from './query'

type Route = [Context['request']['method'], string, (context: Context) => ReturnType<typeof ok>]
type Platform = 'web' | 'mobile' | 'server'
type Messages = Record<string, string>
const shippedFiles: Record<Platform, Record<string, Messages>> = {
  web: { hi: webHi }, mobile: { en: mobileEn, hi: mobileHi }, server: { hi: serverHi },
}

const first = () => [
  { code: 'en', name: 'English', nativeName: 'English', enabled: true },
  { code: 'hi', name: 'Hindi', nativeName: 'हिन्दी', enabled: true },
]

/** What a test may look at or change: the languages, and changed wording by "platform language". */
export const wordings = { languages: first(), changed: {} as Record<string, Messages>, extra: {} as Record<string, Messages> }
export function resetTranslations() {
  Object.assign(wordings, { languages: first(), changed: {}, extra: {} })
}

const shipped = (platform: Platform, language: string): Messages => ({ ...shippedFiles[platform][language], ...wordings.extra[`${platform} ${language}`] })
const changed = (platform: Platform, language: string) => (wordings.changed[`${platform} ${language}`] ??= {})
const keysOf = (platform: Platform) => {
  const keys = new Set(Object.values(shippedFiles[platform]).flatMap(Object.keys))
  for (const [at, messages] of Object.entries(wordings.extra)) if (at.startsWith(`${platform} `)) Object.keys(messages).forEach((k) => keys.add(k))
  return keys
}
const added = (platform: Platform) =>
  Object.entries(wordings.changed).flatMap(([at, messages]) => (at.startsWith(`${platform} `) ? Object.keys(messages) : []))

function rows(platform: Platform, language: string) {
  const known = keysOf(platform)
  return [...new Set([...known, ...added(platform)])].sort().map((key) => {
    const english = changed(platform, 'en')[key] ?? shipped(platform, 'en')[key] ?? key
    const comes = shipped(platform, language)[key] ?? (language === 'en' && platform !== 'mobile' && known.has(key) ? key : '')
    const mine = changed(platform, language)[key]
    const state = mine !== undefined ? (known.has(key) && comes ? 'changed' : 'added') : comes ? 'shipped' : 'missing'
    return { key, english, value: mine ?? comes, shipped: comes, state, updatedAt: mine === undefined ? null : '2026-11-28T10:00:00Z' }
  })
}

const names = (text: string) => [...new Set(text.match(/\{[A-Za-z][A-Za-z0-9]*\}/g) ?? [])].sort().join(' ')

function write(platform: Platform, language: string, key: string, value: string, field: string) {
  const row = rows(platform, language).find((r) => r.key === key)
  if (!row && platform !== 'mobile') invalid(field, 'The program has no such text.')
  if (!value.trim()) invalid(field, 'Enter the wording.')
  const source = row ? row.english : value
  if (names(source) !== names(value)) invalid(field, `Keep exactly these, as they are filled in: ${names(source)}`)
  changed(platform, language)[key] = value.trim()
}

const asked = (query: Record<string, string> | undefined) => ({ platform: (query?.platform ?? 'web') as Platform, language: query?.language ?? 'en' })

export const translationRoutes: Route[] = [
  ['GET', '/i18n/languages', () => ok({ languages: wordings.languages.filter((l) => l.enabled).map(({ enabled: _, ...l }) => l), default: 'en' })],
  ['GET', '/i18n/web/:language', ({ params }) => {
    const [language] = params
    if (!wordings.languages.some((l) => l.code === language && l.enabled)) refuse(404, 'There is nothing at this address.')
    const messages: Messages = {}
    for (const tongue of language === 'en' ? ['en'] : ['en', language]) {
      for (const platform of ['server', 'web'] as const) Object.assign(messages, shipped(platform, tongue), changed(platform, tongue))
    }
    return ok({ platform: 'web', language, messages })
  }],
  ['PUT', '/profile/language', ({ db, body, me }) => {
    const self = me()
    const language = String(body.language)
    if (!wordings.languages.some((l) => l.code === language && l.enabled)) invalid('language', 'Choose a language.')
    const profile = db.profiles[self.id]
    if (profile) profile.language = language
    return done
  }],
  ['GET', '/admin/i18n/languages', ({ me }) => {
    me('platform:translations.translation.read')
    return ok({
      items: wordings.languages.map((l) => ({
        ...l,
        progress: (['web', 'mobile', 'server'] as const).map((platform) => {
          const all = rows(platform, l.code)
          return { platform, translated: all.filter((r) => r.state !== 'missing').length, total: all.length }
        }),
      })),
    })
  }],
  ['POST', '/admin/i18n/languages', ({ body, me }) => {
    me('platform:translations.translation.update')
    const code = String(body.code)
    if (!/^[a-z]{2,3}(-[A-Z]{2})?$/.test(code)) invalid('code', 'Enter a language code such as ta or pt-BR.')
    if (wordings.languages.some((l) => l.code === code)) invalid('code', 'This language is there already.')
    wordings.languages.push({ code, name: String(body.name), nativeName: String(body.nativeName), enabled: false })
    return done
  }],
  ['PATCH', '/admin/i18n/languages/:code', ({ body, params, me }) => {
    me('platform:translations.translation.update')
    const language = wordings.languages.find((l) => l.code === params[0]) ?? refuse(404, 'There is nothing at this address.')
    if (!body.enabled && language.code === 'en') refuse(409, 'English is what everything falls back to. It stays on.')
    Object.assign(language, { name: String(body.name), nativeName: String(body.nativeName), enabled: Boolean(body.enabled) })
    return done
  }],
  ['GET', '/admin/i18n/translations', ({ request, me }) => {
    me('platform:translations.translation.read')
    const { platform, language } = asked(request.query)
    return ok(queryList(rows(platform, language), request.query ?? {}, {
      text: (r) => `${r.key} ${r.english} ${r.value}`,
      filters: { state: (r) => r.state },
      sorts: { key: (r) => r.key },
    }))
  }],
  ['GET', '/admin/i18n/translations/export', ({ request, me }) => {
    me('platform:translations.translation.read')
    const { platform, language } = asked(request.query)
    return ok({ platform, language, messages: Object.fromEntries(rows(platform, language).filter((r) => r.value).map((r) => [r.key, r.value])) })
  }],
  ['PUT', '/admin/i18n/translations', ({ body, me }) => {
    me('platform:translations.translation.update')
    write(body.platform as Platform, String(body.language), String(body.key), String(body.value), 'value')
    return done
  }],
  ['POST', '/admin/i18n/translations/reset', ({ body, me }) => {
    me('platform:translations.translation.update')
    const platform = body.platform as Platform
    if (body.language) delete changed(platform, String(body.language))[String(body.key)]
    else {
      if (keysOf(platform).has(String(body.key))) refuse(409, 'This text comes with the program. It can be reset in one language at a time, not removed.')
      for (const [at, messages] of Object.entries(wordings.changed)) if (at.startsWith(`${platform} `)) delete messages[String(body.key)]
    }
    return done
  }],
  ['POST', '/admin/i18n/translations/import', ({ body, me }) => {
    me('platform:translations.translation.update')
    const messages = body.messages as Messages
    const before = structuredClone(wordings.changed)
    try {
      for (const [key, value] of Object.entries(messages)) write(body.platform as Platform, String(body.language), key, value, 'messages')
    } catch (error) {
      wordings.changed = before
      throw error
    }
    return ok({ imported: Object.keys(messages).length })
  }],
]
