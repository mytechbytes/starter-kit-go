// The team one is working in, at the head of the menu, and the way to another.
import { CheckIcon, ChevronsUpDownIcon, PlusIcon, SettingsIcon, UsersRoundIcon } from 'lucide-react'
import { useLocation, useNavigate } from 'react-router-dom'

import { useSession } from '@/auth/session'
import { Avatar } from '@/components/app/avatar'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from '@/components/ui/sidebar'
import { useSwitchTeam } from '@/features/teams/model'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

export function TeamSwitcher() {
  const { teams, activeTeamId } = useSession()
  const navigate = useNavigate()
  const { pathname } = useLocation()
  const switchTo = useSwitchTeam()
  const active = teams.find((t) => t.id === activeTeamId)

  const choose = async (teamId: string, name: string) => {
    if (teamId === activeTeamId || !(await switchTo(teamId))) return
    toast.success(tr('You are now in {name}.', { name }))
    // On a page of the team just left, the same page of the new one.
    const [, root, shown, tab] = pathname.split('/')
    if (root === 'teams' && shown) navigate(`/teams/${teamId}${tab ? `/${tab}` : ''}`)
  }

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <SidebarMenuButton
                className="h-12 gap-3 border bg-card"
                // The name holds what the button shows, so that it can be asked for by it (WCAG 2.5.3).
                aria-label={active
                  ? tr('Current team: {name}, {role}. Switch team', { name: active.name, role: tr(active.roleName) })
                  : `${tr('No team')}. ${tr('Choose one')}`}
              />
            }
          >
            {active ? <Avatar name={active.name} url={active.logoUrl} className="size-8 rounded-lg text-xs" /> : <UsersRoundIcon />}
            <span className="grid min-w-0 flex-1 text-left leading-tight group-data-[collapsible=icon]:hidden">
              <span className="truncate font-medium">{active?.name ?? tr('No team')}</span>{' '}
              <span className="truncate text-xs text-muted-foreground">{tr(active?.roleName ?? msg('Choose one'))}</span>
            </span>
            <ChevronsUpDownIcon className="text-neutral group-data-[collapsible=icon]:hidden" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-64">
            {teams.length > 0 && (
              <DropdownMenuGroup>
                <DropdownMenuLabel>{tr('Your teams')}</DropdownMenuLabel>
                {teams.map((team) => (
                  <DropdownMenuItem key={team.id} onClick={() => void choose(team.id, team.name)}>
                    <Avatar name={team.name} url={team.logoUrl} className="size-6 rounded-md text-[0.65rem]" />
                    <span className="min-w-0 flex-1 truncate">{team.name}</span>
                    {team.id === activeTeamId && <CheckIcon aria-label={tr('Current')} />}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuGroup>
            )}
            <DropdownMenuSeparator />
            {active && (
              <DropdownMenuItem onClick={() => navigate(`/teams/${active.id}`)}>
                <SettingsIcon />{tr('Open this team')}</DropdownMenuItem>
            )}
            <DropdownMenuItem onClick={() => navigate('/settings/teams')}>
              <PlusIcon />{tr('All teams')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  )
}
