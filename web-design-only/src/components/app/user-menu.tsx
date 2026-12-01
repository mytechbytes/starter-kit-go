import { useQueryClient } from '@tanstack/react-query'
import { ChevronDownIcon, LogOutIcon, SlidersHorizontalIcon, UserIcon } from 'lucide-react'
import { useNavigate } from 'react-router-dom'

import { authApi } from '@/api'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { sessionKey, useSession } from '@/auth/session'
import { initials, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'

export function UserMenu() {
  const navigate = useNavigate()
  const client = useQueryClient()
  const { name, roleName } = useSession().user
  const signOut = async () => {
    try {
      await authApi.signOut()
    } catch (error) {
      toast.error(`You are signed out here, but the server did not confirm it: ${messageOf(error)}`)
    }
    // The sign-in page, with nothing kept of this person.
    navigate('/sign-in', { replace: true })
    client.setQueryData(sessionKey, null)
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' })
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" className="h-12 gap-3 px-2" aria-label={`Account of ${name}`} />}>
        <span aria-hidden className="grid size-9 place-items-center rounded-full bg-primary-soft text-sm font-semibold text-primary-strong">
          {initials(name)}
        </span>
        <span className="hidden text-left leading-tight md:grid">
          <span className="text-sm font-medium">{name}</span>
          <span className="text-xs font-normal text-muted-foreground">{roleName}</span>
        </span>
        <ChevronDownIcon className="hidden text-neutral md:block" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        <DropdownMenuItem onClick={() => navigate('/profile')}>
          <UserIcon />
          Profile
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => navigate('/settings')}>
          <SlidersHorizontalIcon />
          Account settings
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => void signOut()}>
          <LogOutIcon />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
