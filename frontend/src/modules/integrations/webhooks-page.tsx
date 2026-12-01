// Where a team's news is sent: its webhooks. Each has its own page with what was sent.
import { useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'

import { type TeamDetail } from '@/api'
import { PageHeader, Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { rowButton } from '@/features/settings/edit-value'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { messageOf } from '@/lib/format'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

import { type Webhooks } from './api'
import { HookStanding, type Secret, SecretDialog, secretNote, useWebhooks, webhooksKey } from './model'
import { integrationsMay } from './permissions'
import { WebhookDialog } from './webhook-form'

function List({ team, data }: { team: TeamDetail; data: Webhooks }) {
  const client = useQueryClient()
  const [adding, setAdding] = useState(false)
  const [secret, setSecret] = useState<Secret | null>(null)
  const mayUpdate = team.permissions.includes(integrationsMay.updateWebhooks)
  return (
    <>
      <Card>
        <CardContent>
          <SettingsPanel title={tr('Webhooks')} note={tr('Signed messages to your own systems when something happens in the team.')}>
            {data.items.length === 0 && <p className="py-5 text-muted-foreground">{tr('No webhooks yet.')}</p>}
            {data.items.map((hook) => (
              <SettingRow
                key={hook.id}
                title={hook.description || hook.url}
                tag={<HookStanding hook={hook} />}
                description={
                  <span className="grid gap-1">
                    <span className="break-all">{hook.url}</span>
                    <span>{tr('{n} events. Set up by {name}.', { n: hook.events.length, name: hook.keptBy })}</span>
                  </span>
                }
              >
                <Link
                  to={`/teams/${team.id}/webhooks/${hook.id}`}
                  className={cn(buttonVariants({ variant: 'outline' }), rowButton)}
                  aria-label={tr('View {value}', { value: hook.description || hook.url })}
                >{tr('View')}</Link>
              </SettingRow>
            ))}
          </SettingsPanel>
          {mayUpdate && !team.archivedAt && (
            <Button className="mt-5" onClick={() => setAdding(true)}>
              <PlusIcon />{tr('Add webhook')}</Button>
          )}
        </CardContent>
      </Card>
      <WebhookDialog
        team={team}
        offered={data.events}
        open={adding}
        onOpenChange={setAdding}
        onSaved={(value) => {
          if (value) setSecret({ title: tr('Signing secret'), note: secretNote(), value })
          return client.invalidateQueries({ queryKey: webhooksKey(team.id) })
        }}
      />
      <SecretDialog secret={secret} onDone={() => setSecret(null)} />
    </>
  )
}

function Page({ team }: { team: TeamDetail }) {
  const { data, error, refetch } = useWebhooks(team.id)
  return (
    <>
      <TeamNav team={team} current="webhooks" />
      <PageHeader title={tr('Webhooks')} description={tr('How {name} tells other systems what happens.', { name: team.name })} />
      {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : !data ? <Skeleton className="h-96" /> : <List team={team} data={data} />}
    </>
  )
}

export default function WebhooksPage() {
  return <WithTeam needs={integrationsMay.viewWebhooks}>{(team) => <Page team={team} />}</WithTeam>
}
