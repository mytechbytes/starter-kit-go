// What the screens of API keys and webhooks share: the names of events, showing a secret the one time there is, and
// reading a team's webhooks.
import { useQuery } from '@tanstack/react-query'
import { CopyIcon } from 'lucide-react'

import { Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

import { type Webhook, webhooksApi } from './api'
import { named } from '@/core/modules'

/** What each event means. One the screens do not know yet is shown by its name alone. */
const eventLabels: Record<string, string> = {
  'team.updated': msg('Team details changed'),
  'team.archived': msg('Team archived'),
  'team.restored': msg('Team restored'),
  'team.ownership_transferred': msg('Ownership transferred'),
  'team.member_added': msg('Member added'),
  'team.member_role_changed': msg('Member’s role changed'),
  'team.member_suspended': msg('Member suspended'),
  'team.member_reactivated': msg('Member reactivated'),
  'team.member_removed': msg('Member removed'),
  'team.member_left': msg('Member left'),
  'team.member_invited': msg('Invitation sent'),
  'team.invitation_accepted': msg('Invitation accepted'),
  'team.invitation_rejected': msg('Invitation declined'),
  'team.invitation_cancelled': msg('Invitation withdrawn'),
  'webhook.ping': msg('Test message'),
}

export const eventName = (event: string) => {
  // The core's events and those of modules, each saying what its own are called.
  const label = eventLabels[event] ?? named('teamEvents')[event]
  return label ? tr(label) : event
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(tr('Copied.'))
  } catch {
    // A browser may refuse, such as over plain http: the text can still be selected.
    toast.error(tr('Could not copy. Select the text and copy it.'))
  }
}

export interface Secret {
  title: string
  note: string
  value: string
}

/** A key or a signing secret, shown once: it closes only by saying it has been kept. */
export function SecretDialog({ secret, onDone }: { secret: Secret | null; onDone: () => void }) {
  return (
    <Dialog open={secret !== null} onOpenChange={() => {}}>
      <DialogContent className="sm:max-w-md" showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{secret?.title}</DialogTitle>
          <DialogDescription>{secret?.note}</DialogDescription>
        </DialogHeader>
        <code aria-label={secret?.title} className="rounded-lg bg-muted p-3 font-mono text-sm break-all select-all">{secret?.value}</code>
        <DialogFooter>
          <Button variant="outline" onClick={() => void copy(secret?.value ?? '')}>
            <CopyIcon />{tr('Copy')}</Button>
          <Button onClick={onDone}>{tr('I have saved it')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export const webhooksKey = (teamId: string) => ['team-webhooks', teamId]
export const useWebhooks = (teamId: string) => useQuery({ queryKey: webhooksKey(teamId), queryFn: () => webhooksApi.list(teamId) })

/** Whether it sends, in a word. */
export function HookStanding({ hook }: { hook: Webhook }) {
  if (!hook.enabled) return <Status tone="plain">{tr('Off')}</Status>
  if (hook.stopped) return <Status tone="warn">{tr('Stopped')}</Status>
  return <Status tone="good">{tr('On')}</Status>
}

export const secretNote = () => tr('Your system checks each message’s signature with it. Copy it now: it is not shown again.')
