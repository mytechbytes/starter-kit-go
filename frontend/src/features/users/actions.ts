// What can be done to users. Used by the list and by a user's own page. Each action needs a permission, and the server
// asks again: nobody changes an account that can do more than they can.
import { BanIcon, KeyRoundIcon, LogOutIcon, MailIcon, Trash2Icon, UserCheckIcon, UserXIcon } from 'lucide-react'

import { may } from '@/auth/permissions'
import { type BulkAction, type User, type UserAction, usersApi } from '@/api'
import type { Action } from '@/components/app/actions'
import { useCan, useSession } from '@/auth/session'
import { tr } from '@/lib/i18n'

/** "Asha Okafor", or "3 users". */
const who = (rows: User[]) => (rows.length === 1 ? rows[0].name : tr('{count} users', { count: rows.length }))
const ids = (rows: User[]) => rows.map((u) => u.id)

/** One account by its own address, several together: all of them or none. */
const run = (action: BulkAction & UserAction) => (rows: User[]) =>
  rows.length === 1 ? usersApi.act(rows[0].id, action) : usersApi.bulk(action, ids(rows))

type Needing = Action<User> & { needs: string }

export function useUserActions(): Action<User>[] {
  const { user: me } = useSession()
  const can = useCan()
  const other = (u: User) => u.id !== me.id
  const actions: Needing[] = [
    {
      needs: may.updateUsers,
      id: 'invite',
      label: tr('Resend invitation'),
      icon: MailIcon,
      bulk: true,
      available: (u) => other(u) && u.status === 'invited',
      run: run('invite'),
      done: (rows) => tr('Invitation sent to {value}.', { value: who(rows) }),
    },
    {
      needs: may.updateUsers,
      id: 'activate',
      label: tr('Activate'),
      icon: UserCheckIcon,
      bulk: true,
      available: (u) => other(u) && (u.status === 'deactivated' || u.status === 'suspended'),
      run: run('activate'),
      done: (rows) => tr('Activated {value}.', { value: who(rows) }),
    },
    {
      needs: may.updateUsers,
      id: 'suspend',
      label: tr('Suspend'),
      icon: BanIcon,
      bulk: true,
      available: (u) => other(u) && u.status === 'active',
      confirm: (rows) => ({ title: tr('Suspend {value}?', { value: who(rows) }), description: tr('They are signed out and told. They cannot sign in until activated again.'), action: tr('Suspend') }),
      run: run('suspend'),
      done: (rows) => tr('Suspended {value}.', { value: who(rows) }),
    },
    {
      needs: may.updateUsers,
      id: 'deactivate',
      label: tr('Deactivate'),
      icon: UserXIcon,
      bulk: true,
      available: (u) => other(u) && (u.status === 'active' || u.status === 'suspended'),
      confirm: (rows) => ({ title: tr('Deactivate {value}?', { value: who(rows) }), description: tr('They are signed out and told. Everything of theirs is kept.'), action: tr('Deactivate') }),
      run: run('deactivate'),
      done: (rows) => tr('Deactivated {value}.', { value: who(rows) }),
    },
    {
      needs: may.deleteUsers,
      id: 'delete',
      label: tr('Delete'),
      icon: Trash2Icon,
      destructive: true,
      bulk: true,
      available: other,
      confirm: (rows) => ({ title: tr('Delete {value}?', { value: who(rows) }), description: tr('This cannot be undone. Teams that are theirs alone are deleted too.'), action: tr('Delete') }),
      run: (rows) => (rows.length === 1 ? usersApi.remove(rows[0].id) : usersApi.bulk('delete', ids(rows))),
      done: (rows) => tr('Deleted {value}.', { value: who(rows) }),
    },
  ]
  return actions.filter((a) => can(a.needs))
}

/** What is done to one account only, from its own page. */
export function useAccountActions(): Action<User>[] {
  const { user: me } = useSession()
  const can = useCan()
  const other = (u: User) => u.id !== me.id
  const one = (action: UserAction) => ([u]: User[]) => usersApi.act(u.id, action)
  const actions: Needing[] = [
    {
      needs: may.updateUsers,
      id: 'password-reset',
      label: tr('Send password reset'),
      icon: KeyRoundIcon,
      available: (u) => other(u) && u.status === 'active' && u.email !== null,
      confirm: ([u]) => ({ title: tr('Send a password reset?'), description: tr('{email} gets a link to choose a new password. You do not see it.', { email: u.email ?? '' }), action: tr('Send') }),
      run: one('password-reset'),
      done: ([u]) => tr('A link was sent to {email}.', { email: u.email ?? '' }),
    },
    {
      needs: may.updateUsers,
      id: 'confirmation',
      label: tr('Resend confirmation'),
      icon: MailIcon,
      available: (u) => other(u) && u.status === 'pending' && u.email !== null,
      run: one('confirmation'),
      done: ([u]) => tr('A link was sent to {email}.', { email: u.email ?? '' }),
    },
    {
      needs: may.updateUsers,
      id: 'sign-out',
      label: tr('Sign out everywhere'),
      icon: LogOutIcon,
      available: (u) => other(u) && u.status === 'active',
      confirm: ([u]) => ({ title: tr('Sign {name} out everywhere?', { name: u.name }), description: tr('Every device has to sign in again.'), action: tr('Sign out') }),
      run: one('sign-out'),
      done: ([u]) => tr('Signed {name} out everywhere.', { name: u.name }),
    },
  ]
  return actions.filter((a) => can(a.needs))
}
