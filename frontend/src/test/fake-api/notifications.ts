// Notifications, choices and message wording, as the stand-in server keeps them.
import type { Channel, MessageTemplate, Notice } from '@/api/schema'

import { type Context, type Database, invalid, newId, now, ok, refuse } from './kit'
import { support } from './support'
import { queryList } from './query'
import { wordings } from './translations'

// Who is listening for news, and how to tell them: the stand-in for the live connection.
let listeners = new Set<() => void>()

export function resetListeners() {
  listeners = new Set()
}

export const fakeListen = (onChange: () => void) => {
  listeners.add(onChange)
  return () => void listeners.delete(onChange)
}

/** As the server does once a change is kept: heard a moment later, by whoever is then looking. */
const publish = () => setTimeout(() => listeners.forEach((hear) => hear()))

type News = Pick<Notice, 'category' | 'event' | 'title' | 'body' | 'link' | 'teamId'>

export function tell(db: Database, userId: string, news: News) {
  if (db.choices[userId]?.[`${news.category} in_app`] === false) return
  db.notifications.unshift({ id: newId('n'), userId, read: false, archived: false, createdAt: now(), ...news })
  publish()
}

/** Gives someone news from a test, as something done elsewhere would. */
export function notify(db: Database, userId: string, title: string) {
  tell(db, userId, { category: 'team', event: 'team.role_changed', title, body: 'Something changed.', link: '/settings/teams', teamId: null })
}

const categories = [
  { key: 'security', label: 'Security alerts', description: 'Sign-ins from a new device and changes to how you sign in.', channels: ['in_app', 'email', 'sms'] },
  { key: 'team', label: 'Teams', description: 'Invitations, and changes to your place in a team.', channels: ['in_app', 'email', 'sms'] },
] as const

function preferences(db: Database, userId: string) {
  const user = db.users.find((u) => u.id === userId)!
  return ok({
    categories: categories.map((c) => ({
      key: c.key, label: c.label, description: c.description,
      channels: [...c.channels, ...(support.push.available ? (['push'] as const) : [])].map((channel) => {
        const locked = c.key === 'security' && (channel === 'in_app' || channel === 'email')
        return {
          channel, locked, unavailable: (channel === 'sms' && !user.phone) || (channel === 'push' && !support.push.devices.some((d) => d.userId === userId)),
          enabled: locked || (db.choices[userId]?.[`${c.key} ${channel}`] ?? channel !== 'sms'),
        }
      }),
    })),
  })
}

const messages: { event: string; channel: Channel; category: string; name: string; subject: string; body: string; variables: string[]; required: string[] }[] = [
  {
    event: 'auth.reset_password', channel: 'email', category: 'account', name: 'Reset a password', subject: 'Choose a new password for {{.App}}',
    body: 'Hello {{.Name}},\n\nChoose a new password here:\n\n{{.Link}}', variables: ['App', 'Link', 'Name'], required: ['Link'],
  },
  {
    event: 'auth.sign_in_code', channel: 'sms', category: 'account', name: 'Code for a mobile number', subject: '',
    body: '{{.Code}} is your {{.App}} code.', variables: ['App', 'Code'], required: ['Code'],
  },
  {
    event: 'team.member_added', channel: 'in_app', category: 'team', name: 'Added to a team', subject: 'You were added to {{.Team}}',
    body: 'As {{.Role}}.', variables: ['App', 'Role', 'Team'], required: [],
  },
]
const examples: Record<string, string> = {
  App: 'Starter Kit', Link: 'https://app.example.com/reset-password#token=example', Name: 'Sam Taylor', Code: '123456', Team: 'Acme', Role: 'Member',
}

/** The built-in wording in other languages: only what a test needs. A message without one is written from the English. */
const translated: Record<string, { subject: string; body: string }> = {
  'hi auth.reset_password email': { subject: '{{.App}} के लिए नया पासवर्ड चुनें', body: 'नमस्ते {{.Name}},\n\nयहाँ नया पासवर्ड चुनें:\n\n{{.Link}}' },
}

const keptAs = (language: string, m: (typeof messages)[number]) => `${language} ${m.event} ${m.channel}`

function languageOf({ request }: Context) {
  const language = String(request.query?.language ?? 'en')
  if (!wordings.languages.some((l) => l.code === language)) invalid('language', 'Choose a language.')
  return language
}

function template(db: Database, m: (typeof messages)[number], language: string): MessageTemplate {
  const own = db.wording[keptAs(language, m)]
  const built = translated[keptAs(language, m)] ?? { subject: m.subject, body: m.body }
  return {
    language, event: m.event, channel: m.channel, category: m.category, name: m.name,
    subject: own?.subject ?? built.subject, body: own?.body ?? built.body,
    changed: own !== undefined, updatedAt: own ? now() : null, builtIn: built,
    variables: m.variables.map((name) => ({ name, example: examples[name] })), required: m.required,
  }
}

function named({ params }: Context) {
  return messages.find((m) => m.event === params[0] && m.channel === params[1]) ?? refuse(404, 'There is nothing at this address.')
}

function worded(context: Context) {
  const message = named(context)
  const subject = String(context.body.subject ?? '').trim()
  const body = String(context.body.body ?? '').trim()
  if (message.channel !== 'sms' && !subject) invalid('subject', 'Enter a subject.')
  for (const [field, text] of [['subject', subject], ['body', body]]) {
    for (const [, name] of text.matchAll(/\{\{\.(\w+)\}\}/g)) {
      if (!message.variables.includes(name)) invalid(field, `This message has no {{.${name}}}.`)
    }
  }
  for (const name of message.required) {
    if (!body.includes(`{{.${name}}}`)) invalid('body', `Keep {{.${name}}}: the message is no use without it.`)
  }
  return { message, subject, body }
}

const filled = (text: string) => text.replace(/\{\{\.(\w+)\}\}/g, (_, name: string) => examples[name])

type Route = [Context['request']['method'], string, (context: Context) => ReturnType<typeof ok>]

const mine = (db: Database, userId: string) => db.notifications.filter((n) => n.userId === userId)

const change = (what: 'read' | 'unread' | 'archive' | 'restore' | 'delete'): Route => [
  'POST', `/notifications/${what}`, ({ db, body, me }) => {
    const self = me()
    const ids = Array.isArray(body.ids) ? body.ids.map(String) : []
    const chosen = mine(db, self.id).filter((n) => ids.includes(n.id))
    if (what === 'delete') db.notifications = db.notifications.filter((n) => !chosen.includes(n))
    for (const n of chosen) {
      if (what === 'read') n.read = true
      if (what === 'unread') n.read = false
      if (what === 'archive') Object.assign(n, { archived: true, read: true })
      if (what === 'restore') n.archived = false
    }
    publish()
    return ok({ changed: chosen.length })
  },
]

export const notificationRoutes: Route[] = [
  ['GET', '/notifications', ({ db, request, me }) => {
    const self = me()
    const status = request.query?.status ?? ''
    const rows = mine(db, self.id)
      .filter((n) => (status === 'archived' ? n.archived : status === 'all' ? true : !n.archived))
      .filter((n) => (status === 'unread' ? !n.read : status === 'read' ? n.read : true))
      .map(({ userId: _, ...n }) => n)
    const { status: __, ...query } = request.query ?? {}
    return ok(queryList(rows, query, {
      text: (n) => `${n.title} ${n.body}`,
      filters: { category: (n) => n.category },
      sorts: { createdAt: (n) => n.createdAt },
    }))
  }],
  ['GET', '/notifications/summary', ({ db, me }) => ok({ unread: mine(db, me().id).filter((n) => !n.read && !n.archived).length })],
  change('read'),
  change('unread'),
  change('archive'),
  change('restore'),
  change('delete'),
  ['POST', '/notifications/read-all', ({ db, me }) => {
    const unread = mine(db, me().id).filter((n) => !n.read && !n.archived)
    for (const n of unread) n.read = true
    publish()
    return ok({ changed: unread.length })
  }],
  ['GET', '/notifications/preferences', ({ db, me }) => preferences(db, me().id)],
  ['PUT', '/notifications/preferences', ({ db, body, me }) => {
    const self = me()
    for (const c of body.changes as { category: string; channel: string; enabled: boolean }[]) {
      if (c.category === 'security' && (c.channel === 'in_app' || c.channel === 'email') && !c.enabled) invalid('changes', 'One of these choices cannot be changed.')
      ;(db.choices[self.id] ??= {})[`${c.category} ${c.channel}`] = c.enabled
    }
    return preferences(db, self.id)
  }],

  ['GET', '/admin/notification-templates', (context) => {
    context.me('platform:notifications.template.read')
    const language = languageOf(context)
    return ok({ items: messages.map((m) => template(context.db, m, language)) })
  }],
  ['PUT', '/admin/notification-templates/:event/:channel', (context) => {
    context.me('platform:notifications.template.update')
    const { message, subject, body } = worded(context)
    const language = languageOf(context)
    context.db.wording[keptAs(language, message)] = { subject, body }
    return ok(template(context.db, message, language))
  }],
  ['DELETE', '/admin/notification-templates/:event/:channel', (context) => {
    context.me('platform:notifications.template.update')
    const message = named(context)
    const language = languageOf(context)
    delete context.db.wording[keptAs(language, message)]
    return ok(template(context.db, message, language))
  }],
  ['POST', '/admin/notification-templates/:event/:channel/preview', (context) => {
    context.me('platform:notifications.template.update')
    const { subject, body } = worded(context)
    return ok({ subject: filled(subject), body: filled(body) })
  }],
]
