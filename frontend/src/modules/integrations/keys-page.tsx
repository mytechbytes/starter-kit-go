// A team's API keys: what programs may do in it. A key is shown once, when it is made.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'

import { type TeamDetail } from '@/api'
import { confirm } from '@/components/app/confirm'
import { ChecksField, FormDialog, SelectField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { messageOf, onDay, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type ApiKey, type ApiKeys, keysApi } from './api'
import { type Secret, SecretDialog } from './model'
import { integrationsMay } from './permissions'

const keysKey = (teamId: string) => ['team-api-keys', teamId]
const readTeam = 'team:teams.team.read'

const standing = {
  active: { tone: 'good', label: msg('Active') },
  stopped: { tone: 'warn', label: msg('Stopped') },
  expired: { tone: 'plain', label: msg('Expired') },
  revoked: { tone: 'plain', label: msg('Revoked') },
} as const

const lengths = [
  { days: 30, label: msg('30 days') },
  { days: 90, label: msg('90 days') },
  { days: 180, label: msg('180 days') },
  { days: 365, label: msg('1 year') },
]

function Create({ team, data, open, onOpenChange, onMade }: {
  team: TeamDetail
  data: ApiKeys
  open: boolean
  onOpenChange: (open: boolean) => void
  onMade: (secret: string) => void
}) {
  const overview = useOverview()
  if (!overview.data) return null
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={tr('Create API key')}
      description={tr('A program that holds it can do what you tick here, in {name} only.', { name: team.name })}
      submitLabel={tr('Create key')}
      schema={z.object({
        name: z.string().trim().min(1, msg('Enter a name.')).max(80, msg('Use at most 80 characters.')),
        permissions: z.array(z.string()),
        days: z.string(),
        rate: z.string().refine((v) => /^\d+$/.test(v) && Number(v) >= 1 && Number(v) <= 1000, msg('Choose from 1 to 1,000 requests a minute.')),
        currentPassword: proofRule(overview.data),
      })}
      defaultValues={{ name: '', permissions: [readTeam], days: '90', rate: '120', currentPassword: '' }}
      onSubmit={async (input) => {
        const made = await keysApi.create(team.id, {
          name: input.name, permissions: input.permissions, expiresInDays: Number(input.days), ratePerMinute: Number(input.rate),
          currentPassword: input.currentPassword,
        })
        // The next dialog opens once this one has closed.
        setTimeout(() => onMade(made.secret))
      }}
    >
      <TextField name="name" label={tr('Name')} description={tr('What uses it, so that you know which to revoke.')} autoComplete="off" />
      <ChecksField
        name="permissions"
        label={tr('What it may do')}
        options={data.permissions.filter((p) => p.grantable).map((p) => ({ value: p.permission, label: tr(p.label), fixed: p.permission === readTeam }))}
      />
      <SelectField name="days" label={tr('Stops working after')} options={lengths.map((l) => ({ value: String(l.days), label: tr(l.label) }))} />
      <TextField name="rate" label={tr('Requests a minute')} inputMode="numeric" autoComplete="off" />
      <ProofField overview={overview.data} />
    </FormDialog>
  )
}

function Keys({ team, data }: { team: TeamDetail; data: ApiKeys }) {
  const client = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [secret, setSecret] = useState<Secret | null>(null)
  const mayUpdate = team.permissions.includes(integrationsMay.updateKeys)
  const reload = () => client.invalidateQueries({ queryKey: keysKey(team.id) })
  const labelOf = (permission: string) => tr(data.permissions.find((p) => p.permission === permission)?.label ?? permission)

  const revoke = async (key: ApiKey) => {
    const sure = await confirm({
      title: tr('Revoke {name}?', { name: key.name }),
      description: tr('Whatever uses this key is refused from now on. This cannot be undone.'),
      action: tr('Revoke'),
      destructive: true,
    })
    if (!sure) return
    try {
      await keysApi.revoke(team.id, key.id)
      toast.success(tr('Revoked {name}.', { name: key.name }))
    } catch (error) {
      toast.error(messageOf(error))
    }
    await reload()
  }

  return (
    <>
      <Card>
        <CardContent>
          <SettingsPanel title={tr('Keys')} note={tr('A program sends its key with each request. A key can never do more than whoever made it.')}>
            {data.items.length === 0 && <p className="py-5 text-muted-foreground">{tr('No API keys yet.')}</p>}
            {data.items.map((key) => (
              <SettingRow
                key={key.id}
                title={key.name}
                tag={<Status tone={standing[key.status].tone}>{tr(standing[key.status].label)}</Status>}
                description={
                  <span className="grid gap-1">
                    <span><code className="font-mono">{key.prefix}…</code> · {key.permissions.map(labelOf).join(', ')}</span>
                    <span>
                      {tr('Made by {name} on {day}.', { name: key.createdBy, day: onDay(key.createdAt) })}{' '}
                      {key.revokedAt
                        ? tr('Revoked on {day}.', { day: onDay(key.revokedAt) })
                        : key.status === 'expired'
                          ? tr('Expired on {day}.', { day: onDay(key.expiresAt) })
                          : tr('Expires on {day}.', { day: onDay(key.expiresAt) })}{' '}
                      {key.lastUsedAt ? tr('Last used {when}.', { when: when(key.lastUsedAt) }) : tr('Never used.')}
                    </span>
                    {key.status === 'stopped' && <span>{tr('Whoever made it can no longer do any of this, so it is refused.')}</span>}
                  </span>
                }
              >
                {mayUpdate && (key.status === 'active' || key.status === 'stopped') && (
                  <Button variant="outline" aria-label={tr('Revoke {name}', { name: key.name })} onClick={() => void revoke(key)}>{tr('Revoke')}</Button>
                )}
              </SettingRow>
            ))}
          </SettingsPanel>
          {mayUpdate && !team.archivedAt && (
            <Button className="mt-5" onClick={() => setCreating(true)}>
              <PlusIcon />{tr('Create API key')}</Button>
          )}
        </CardContent>
      </Card>
      <Create
        team={team}
        data={data}
        open={creating}
        onOpenChange={setCreating}
        onMade={(value) => {
          setSecret({ title: tr('Your new API key'), note: tr('Copy it now and keep it somewhere safe: it is not shown again.'), value })
          void reload()
        }}
      />
      <SecretDialog secret={secret} onDone={() => setSecret(null)} />
    </>
  )
}

function Page({ team }: { team: TeamDetail }) {
  const { data, error, refetch } = useQuery({ queryKey: keysKey(team.id), queryFn: () => keysApi.list(team.id) })
  return (
    <>
      <TeamNav team={team} current="api-keys" />
      <PageHeader title={tr('API keys')} description={tr('How programs work with {name}.', { name: team.name })} />
      {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : !data ? <Skeleton className="h-96" /> : <Keys team={team} data={data} />}
    </>
  )
}

export default function ApiKeysPage() {
  return <WithTeam needs={integrationsMay.viewKeys}>{(team) => <Page team={team} />}</WithTeam>
}
