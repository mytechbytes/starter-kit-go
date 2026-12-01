// Invitations waiting for one's own address.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { type MyInvitation, myInvitationsApi } from '@/api'
import { confirm } from '@/components/app/confirm'
import { Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { invitationsKey, useNoticesChanged } from '@/features/notifications/model'
import { RowButton } from '@/features/settings/edit-value'
import { useSwitchTeam, useTeamsChanged } from '@/features/teams/model'
import { messageOf, onDay } from '@/lib/format'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

function Invitation({ invitation, done }: { invitation: MyInvitation; done: () => Promise<unknown> }) {
  const navigate = useNavigate()
  const switchTo = useSwitchTeam()
  const [busy, setBusy] = useState(false)
  const answer = async (work: () => Promise<unknown>) => {
    setBusy(true)
    try {
      await work()
    } catch (error) {
      toast.error(messageOf(error))
      await done()
    }
    setBusy(false)
  }
  return (
    <div role="group" aria-label={tr('Invitation to {teamName}', { teamName: invitation.teamName })} className="flex flex-wrap items-center gap-3 py-4">
      <div className="grid min-w-0 flex-1 basis-56 gap-0.5">
        <h3 className="font-medium break-words">{invitation.teamName}</h3>
        <p className="text-muted-foreground">
          {tr('{invitedBy} invites you as {roleName}. Answer by {day}.', { invitedBy: invitation.invitedBy, roleName: tr(invitation.roleName), day: onDay(invitation.expiresAt) })}</p>
      </div>
      <Button
        variant="ghost"
        disabled={busy}
        onClick={async () => {
          const sure = await confirm({ title: tr('Decline this invitation?'), description: tr('You will not join {teamName}.', { teamName: invitation.teamName }), action: tr('Decline'), destructive: true })
          if (!sure) return
          await answer(async () => {
            await myInvitationsApi.reject(invitation.id)
            toast.success(tr('Invitation declined.'))
            await done()
          })
        }}
      >{tr('Decline')}</Button>
      <RowButton
        disabled={busy}
        onClick={() =>
          void answer(async () => {
            const { teamId } = await myInvitationsApi.accept(invitation.id)
            await switchTo(teamId)
            await done()
            toast.success(tr('You joined {teamName}.', { teamName: invitation.teamName }))
            navigate(`/teams/${teamId}`)
          })
        }
      >{tr('Accept')}</RowButton>
    </div>
  )
}

export function MyInvitations() {
  const teamsChanged = useTeamsChanged()
  const noticesChanged = useNoticesChanged()
  const { data, error, refetch } = useQuery({ queryKey: invitationsKey, queryFn: myInvitationsApi.all })
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!data?.length) return null
  const done = () => Promise.all([refetch(), teamsChanged(), noticesChanged()])
  return (
    <section aria-label={tr('Invitations for you')} className="grid gap-1">
      <h3 className="text-base font-semibold">{tr('Invitations for you')}</h3>
      <div className="divide-y border-y">
        {data.map((invitation) => <Invitation key={invitation.id} invitation={invitation} done={done} />)}
      </div>
    </section>
  )
}
