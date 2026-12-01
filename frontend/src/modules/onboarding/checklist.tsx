// What is left to do after joining, for a person and for a team. The server says which steps concern the one asking and
// which are done; the list goes once all are, or when put away.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CircleCheckIcon, CircleIcon } from 'lucide-react'
import { Link } from 'react-router-dom'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { messageOf } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'
import { toast } from '@/lib/toast'

import { onboardingApi } from './api'
import type { Checklist, OnboardingStep } from './schema'

/** Each step in words, and where it is done: a team's own, where there is a team. */
const steps: Record<OnboardingStep, { label: string; to: (teamId: string) => string }> = {
  profile: { label: msg('Complete your profile'), to: () => '/settings/profile' },
  protect: { label: msg('Protect your account with two-step verification or a passkey'), to: () => '/settings/security' },
  team: { label: msg('Create a team, or join one'), to: () => '/settings/teams' },
  describe: { label: msg('Say what the team is for'), to: (id) => `/teams/${id}` },
  logo: { label: msg('Add a logo'), to: (id) => `/teams/${id}` },
  invite: { label: msg('Invite people'), to: (id) => `/teams/${id}/invitations` },
}

export const onboardingKey = 'onboarding'

function List({ title, queryKey, read, dismiss, teamId = '' }: {
  title: string
  queryKey: string
  read: () => Promise<Checklist>
  dismiss: () => Promise<unknown>
  teamId?: string
}) {
  const client = useQueryClient()
  const key = [onboardingKey, queryKey]
  // Read again on every visit: a step is done elsewhere.
  const { data } = useQuery({ queryKey: key, queryFn: read, staleTime: 0, refetchOnMount: 'always' })
  const away = useMutation({
    mutationFn: dismiss,
    onSuccess: () => client.invalidateQueries({ queryKey: key }),
    onError: (error) => toast.error(messageOf(error)),
  })
  const done = data?.steps.filter((s) => s.done).length ?? 0
  if (!data || data.dismissed || done === data.steps.length) return null
  return (
    <Card>
      <CardContent>
        <section aria-label={title} className="grid gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="text-lg font-semibold">{title}</h2>
            <span className="flex-1 text-sm text-muted-foreground">{tr('{done} of {total} done', { done, total: data.steps.length })}</span>
            <Button variant="ghost" size="sm" disabled={away.isPending} onClick={() => away.mutate()}>{tr('Hide')}</Button>
          </div>
          <ul className="grid gap-2">
            {data.steps.map((step) => (
              <li key={step.key} className="flex items-start gap-3">
                {step.done
                  ? <CircleCheckIcon className="mt-0.5 size-4.5 shrink-0 text-success" aria-hidden />
                  : <CircleIcon className="mt-0.5 size-4.5 shrink-0 text-muted-foreground" aria-hidden />}
                <span className="sr-only">{step.done ? tr('Done:') : tr('To do:')}</span>
                {step.done
                  ? <span className="text-muted-foreground line-through">{tr(steps[step.key].label)}</span>
                  : <Link to={steps[step.key].to(teamId)} className="font-medium text-primary-strong hover:underline">{tr(steps[step.key].label)}</Link>}
              </li>
            ))}
          </ul>
        </section>
      </CardContent>
    </Card>
  )
}

export function MyChecklist() {
  return <List title={tr('Getting started')} queryKey="mine" read={onboardingApi.mine} dismiss={onboardingApi.dismissMine} />
}

export function TeamChecklist({ teamId }: { teamId: string }) {
  return (
    <List
      title={tr('Set up your team')}
      queryKey={teamId}
      teamId={teamId}
      read={() => onboardingApi.team(teamId)}
      dismiss={() => onboardingApi.dismissTeam(teamId)}
    />
  )
}
