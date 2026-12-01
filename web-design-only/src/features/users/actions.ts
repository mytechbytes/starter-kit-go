// What can be done to users. Used by the list and by a user's own page. Each action needs a permission.
import { MailIcon, Trash2Icon, UserCheckIcon, UserXIcon } from 'lucide-react'

import { type User, usersApi } from '@/api'
import type { Action } from '@/components/app/actions'
import { useCan, useSession } from '@/auth/session'

/** "Asha Okafor", or "3 users". */
const who = (rows: User[]) => (rows.length === 1 ? rows[0].name : `${rows.length} users`)
const ids = (rows: User[]) => rows.map((u) => u.id)

export function useUserActions(): Action<User>[] {
  const { user: me } = useSession()
  const can = useCan()
  const other = (u: User) => u.id !== me.id
  const actions: (Action<User> & { needs: string })[] = [
    {
      needs: 'users.update',
      id: 'invite',
      label: 'Resend invitation',
      icon: MailIcon,
      bulk: true,
      available: (u) => other(u) && u.status === 'invited',
      run: (rows) => usersApi.bulk('invite', ids(rows)),
      done: (rows) => `Invitation sent to ${who(rows)}.`,
    },
    {
      needs: 'users.update',
      id: 'enable',
      label: 'Enable',
      icon: UserCheckIcon,
      bulk: true,
      available: (u) => other(u) && u.status === 'disabled',
      run: (rows) => usersApi.bulk('enable', ids(rows)),
      done: (rows) => `Enabled ${who(rows)}.`,
    },
    {
      needs: 'users.update',
      id: 'disable',
      label: 'Disable',
      icon: UserXIcon,
      bulk: true,
      available: (u) => other(u) && u.status === 'active',
      confirm: (rows) => ({ title: 'Disable access?', description: `${who(rows)} cannot sign in until enabled again.`, action: 'Disable' }),
      run: (rows) => usersApi.bulk('disable', ids(rows)),
      done: (rows) => `Disabled ${who(rows)}.`,
    },
    {
      needs: 'users.delete',
      id: 'delete',
      label: 'Delete',
      icon: Trash2Icon,
      destructive: true,
      bulk: true,
      available: other,
      confirm: (rows) => ({ title: `Delete ${who(rows)}?`, description: 'This cannot be undone.', action: 'Delete' }),
      run: (rows) => usersApi.bulk('delete', ids(rows)),
      done: (rows) => `Deleted ${who(rows)}.`,
    },
  ]
  return actions.filter((a) => can(a.needs))
}
