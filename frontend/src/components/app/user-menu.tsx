import { useQueryClient } from '@tanstack/react-query'
import { ChevronDownIcon, LogOutIcon, SlidersHorizontalIcon, UserIcon } from 'lucide-react'
import { useNavigate } from 'react-router-dom'

import { authApi } from '@/api'
import { Avatar } from '@/components/app/avatar'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { farewellKey, sessionKey, useSession } from '@/auth/session'
import { messageOf } from '@/lib/format'
import { browserPush } from '@/lib/push'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

export function UserMenu() {
  const navigate = useNavigate()
  const client = useQueryClient()
  const { name, roleName, avatarUrl } = useSession().user
  const signOut = async () => {
    // Nothing more of this person's should appear on this device.
    await browserPush.unsubscribe()
    try {
      await authApi.signOut()
    } catch (error) {
      toast.error(tr('You are signed out here, but the server did not confirm it: {reason}', { reason: messageOf(error) }))
    }
    // The sign-in page, with nothing kept of this person. The empty farewell tells the guard they left on purpose, as
    // it may notice the session ending before the address has changed.
    client.setQueryData(farewellKey, '')
    navigate('/sign-in', { replace: true })
    client.setQueryData(sessionKey, null)
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' && q.queryKey[0] !== farewellKey[0] })
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" className="h-12 gap-3 px-2" aria-label={`${tr('Account of {name}', { name })}, ${tr(roleName)}`} />}>
        <Avatar name={name} url={avatarUrl} />
        <span className="hidden text-left leading-tight md:grid">
          <span className="text-sm font-medium">{name}</span>{' '}
          <span className="text-xs font-normal text-muted-foreground">{tr(roleName)}</span>
        </span>
        <ChevronDownIcon className="hidden text-neutral md:block" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        <DropdownMenuItem onClick={() => navigate('/profile')}>
          <UserIcon />{tr('Profile')}</DropdownMenuItem>
        <DropdownMenuItem onClick={() => navigate('/settings')}>
          <SlidersHorizontalIcon />{tr('Account settings')}</DropdownMenuItem>
        <DropdownMenuItem onClick={() => void signOut()}>
          <LogOutIcon />{tr('Sign out')}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
