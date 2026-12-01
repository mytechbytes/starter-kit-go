// No screen shows a text that cannot be translated. Every screen is opened with wording that marks what was looked up,
// and whatever is left unmarked, yet is written in the source, would stay English in every language.
import { parse } from '@babel/parser'
import { cleanup, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { wordings } from './fake-api/server'
import { open } from './render'
import { screenKeys } from './texts'

const sources = Object.values(import.meta.glob<string>(['../**/*.{ts,tsx}', '!./**', '!../modules/*/test/**', '!../modules/*/e2e/**'], { query: '?raw', import: 'default', eager: true })).join('\n')
const routes = ['/', '/users', '/users/new', '/users/deleted', '/users/u2', '/users/u2?tab=teams', '/users/u2?tab=activity', '/users/u2?tab=registration', '/roles', '/roles/new', '/roles/permissions', '/roles/manager', '/teams/t1', '/teams/t1/members', '/teams/t1/members/m2', '/teams/t1/invitations', '/teams/t1/roles', '/teams/t1/billing', '/teams/t1/billing/invoices', '/teams/t1/billing/invoices/inv-1', '/teams/t1/billing/invoices/inv-1?checkout=co-1', '/teams/t1/billing/payments', '/teams/t1/api-keys', '/teams/t1/webhooks', '/teams/t1/webhooks/hook-1', '/admin/billing', '/admin/billing/invoices', '/admin/billing/invoices/new', '/admin/billing/invoices/inv-1', '/admin/billing/invoices/inv-3/edit', '/admin/billing/payments', '/admin/billing/plans', '/admin/billing/coupons', '/admin/billing/subscriptions', '/admin/billing/settings', '/admin/teams', '/admin/teams/deleted', '/admin/teams/t1', '/admin/announcements', '/admin/maintenance', '/users/u3?tab=registration', '/admin/audit', '/admin/messages', '/admin/features', '/notifications', '/admin/templates', '/admin/translations?language=hi&q=zzzz', '/admin/translations?tab=languages', '/profile', '/profile?tab=activity', '/profile?tab=access', '/settings/profile', '/settings/security', '/settings/security/history', '/settings/security/activity', '/settings/teams', '/settings/members', '/settings/billing', '/settings/notifications', '/settings/export', '/settings/delete', '/settings/workspace', '/theme', '/nowhere']
const signedOut = ['/sign-in', '/register', '/forgot-password', '/reset-password', '/accept-invitation', '/team-invitation', '/verify-email', '/complete-profile', '/link-account', '/two-factor', '/auth/callback?error=failed', '/terms', '/privacy']

// Names, amounts, places and the like, which are the same in every language, and the pieces of the sentences that hold
// a link, which are marked around the link.
const same = [
  'Starter Kit', 'Sam Taylor', 'Asha Okafor', 'Google', 'Microsoft', 'Team', 'USD', 'USD 20.00', 'USD 49.00', 'USD 49.00 a month',
  'Asia/Kolkata', 'May 13, 2026', 'English', 'New here?', 'I accept the', 'and the', 'Already have one?', 'What we tell you, and how.',
  'Change it under',
  // The names of colours, on the page that shows developers the theme.
  'Blue 600', 'Slate 500', 'Emerald 500', 'Amber 500',
  // Keys of features, which code asks for.
  'billing', 'team_creation', 'passkey_sign_in', 'integrations', 'team.updated', 'team.member_invited',
  // Written by the server, which writes it in the reader's language.
  'Your account is ready.',
  // A permission's name, written by the server; the same words begin a sentence of a screen.
  'Switch maintenance mode',
  // A built-in feature's name, written by the server; the same words begin a sentence of a screen.
  'API keys and webhooks',
]

/** Waits until nothing more arrives: lists and figures are drawn after the page they are on. */
async function settled() {
  for (let before = '', same = 0; same < 3; ) {
    await new Promise((r) => setTimeout(r, 100))
    const now = document.body.innerHTML.length + (document.body.textContent ?? '')
    same = now === before ? same + 1 : 0
    before = now
  }
}

const permissionKey = /^(platform|team|own):[a-z._-]+$/

describe('every screen', () => {
  it('shows only texts that can be translated', async () => {
    const keys = screenKeys(parse)
    const found = new Map<string, string>()
    for (const [path, who] of [...routes.map((r) => [r, 'admin'] as const), ...signedOut.map((r) => [r, null] as const)]) {
      open(path, who)
      wordings.changed['web en'] = Object.fromEntries([...keys].map((k) => [k, `⟦${k}⟧`]))
      await waitFor(() => { if (!document.body.textContent?.includes('⟦')) throw new Error('not worded') }, { timeout: 3000 }).catch(() => found.set(`(never worded) ${path}`, path))
      // What is still loading shows a placeholder: wait for the page itself.
      await waitFor(() => { if (document.querySelector('[data-slot="skeleton"]')) throw new Error('loading') }, { timeout: 3000 }).catch(() => found.set(`(never loaded) ${path}`, path))
      await settled()
      const shown: string[] = []
      const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
      for (let n = walker.nextNode(); n; n = walker.nextNode()) shown.push(n.textContent ?? '')
      document.body.querySelectorAll('[aria-label],[placeholder],[title],[alt]').forEach((e) => ['aria-label', 'placeholder', 'title', 'alt'].forEach((a) => e.getAttribute(a) && shown.push(e.getAttribute(a)!)))
      for (let text of shown) {
        for (let before = ''; before !== text;) { before = text; text = text.replace(/⟦[^⟦⟧]*⟧/g, ' ') }
        // A permission's key is a name in the program, shown beside what it allows.
        for (const piece of text.split(/[⟦⟧]| {2,}|·/).map((s) => s.trim()).filter((s) => /[A-Za-z]{3}/.test(s) && !permissionKey.test(s))) {
          if (sources.includes(`'${piece}'`) || sources.includes(`"${piece}"`) || sources.includes(`>${piece}<`) || (piece.includes(' ') && sources.includes(piece))) found.set(piece, found.get(piece) ?? path)
        }
      }
      cleanup()
    }
    expect([...found].filter(([text]) => !same.includes(text)).map(([text, path]) => `${path}: ${text}`)).toEqual([])
  }, 180_000)
})
