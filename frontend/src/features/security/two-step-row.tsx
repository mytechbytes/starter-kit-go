// Two-step verification: setting up an authenticator app, its recovery codes, and turning it off.
import { useState } from 'react'

import { type Enrollment, type SecurityOverview, securityApi } from '@/api'
import { Form, FormDialog, TextField } from '@/components/app/form'
import { Status } from '@/components/app/page'
import { SettingRow } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { RowButton } from '@/features/settings/edit-value'
import { useSecurityChanged } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { count } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr, trx } from '@/lib/i18n'

const code = z.string().trim().min(6, msg('Enter the code.')).max(20, msg('That is too long.'))

/** Saves text as a file. */
function download(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/plain' }))
  Object.assign(document.createElement('a'), { href: url, download: name }).click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

/** The codes are shown once: closing asks the person to have kept them. */
function RecoveryCodes({ codes, onDone }: { codes: string[] | null; onDone: () => void }) {
  return (
    <Dialog open={codes !== null} onOpenChange={() => {}}>
      <DialogContent className="sm:max-w-md" showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{tr('Your recovery codes')}</DialogTitle>
          <DialogDescription>{tr('Each works once, if you cannot use your app. Keep them somewhere safe: they are not shown again.')}</DialogDescription>
        </DialogHeader>
        <ul aria-label={tr('Recovery codes')} className="grid grid-cols-2 gap-2 rounded-lg bg-muted p-4 font-mono text-sm">
          {codes?.map((c) => <li key={c}>{c}</li>)}
        </ul>
        <DialogFooter>
          <Button variant="outline" onClick={() => download('recovery-codes.txt', `${codes?.join('\n')}\n`)}>{tr('Download')}</Button>
          <Button onClick={onDone}>{tr('I have saved them')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** After the proof: the QR code, then a code from the app. */
function Setup({ enrollment, onClose, onDone }: { enrollment: Enrollment | null; onClose: () => void; onDone: (codes: string[]) => void }) {
  return (
    <Dialog open={enrollment !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="max-h-[90svh] overflow-y-auto sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{tr('Set up your authenticator app')}</DialogTitle>
          <DialogDescription>{tr('Scan the code with an app such as Google Authenticator, Microsoft Authenticator or 1Password.')}</DialogDescription>
        </DialogHeader>
        {enrollment && (
          <>
            <img src={enrollment.qr} alt={tr('QR code for your authenticator app')} width={220} height={220} className="justify-self-center rounded-lg bg-white p-2" />
            <p className="text-sm">
              {trx('Cannot scan it? Type this key instead: {key}', { key: <code className="break-all font-mono font-semibold">{enrollment.secret}</code> })}
            </p>
            <Form
              schema={z.object({ code })}
              defaultValues={{ code: '' }}
              submitLabel={tr('Turn on')}
              onSubmit={async (input) => onDone((await securityApi.turnOnTwoStep(input.code)).recoveryCodes)}
            >
              <TextField name="code" label={tr('Code from the app')} inputMode="numeric" autoComplete="one-time-code" />
            </Form>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function TwoStepRow({ overview }: { overview: SecurityOverview }) {
  const changed = useSecurityChanged()
  const [asking, setAsking] = useState<'on' | 'off' | 'codes' | null>(null)
  const [enrollment, setEnrollment] = useState<Enrollment | null>(null)
  const [codes, setCodes] = useState<string[] | null>(null)
  const on = overview.twoStep.enabled
  const dialog = (name: NonNullable<typeof asking>) => ({ open: asking === name, onOpenChange: (open: boolean) => setAsking(open ? name : null) })
  const both = z.object({ currentPassword: proofRule(overview), code })

  return (
    <>
      <SettingRow
        title={tr('2-step verification')}
        description={
          on
            ? tr('Signing in asks for a code from your app. {count} left.', { count: count(overview.twoStep.recoveryCodesLeft, 'recovery code') })
            : tr('Make your account extra secure: along with your password, you enter a code from an app.')
        }
        tag={<Status tone={on ? 'good' : 'plain'}>{on ? tr('On') : tr('Off')}</Status>}
      >
        {on ? (
          <>
            <RowButton onClick={() => setAsking('codes')}>{tr('New recovery codes')}</RowButton>
            <Button variant="ghost" onClick={() => setAsking('off')}>{tr('Turn off')}</Button>
          </>
        ) : (
          <RowButton aria-label={tr('Turn on 2-step verification')} onClick={() => setAsking('on')}>{tr('Turn on')}</RowButton>
        )}
      </SettingRow>

      <FormDialog
        {...dialog('on')}
        title={tr('Turn on 2-step verification')}
        description={tr('First confirm it is you.')}
        submitLabel={tr('Continue')}
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          const made = await securityApi.setUpTwoStep(input)
          setTimeout(() => setEnrollment(made))
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
      <Setup
        enrollment={enrollment}
        onClose={() => setEnrollment(null)}
        onDone={(made) => {
          setEnrollment(null)
          setCodes(made)
        }}
      />
      <FormDialog
        {...dialog('codes')}
        title={tr('Make new recovery codes')}
        description={tr('The old ones stop working.')}
        submitLabel={tr('Make new codes')}
        schema={both}
        defaultValues={{ currentPassword: '', code: '' }}
        onSubmit={async (input) => {
          const made = (await securityApi.newRecoveryCodes(input)).recoveryCodes
          setTimeout(() => setCodes(made))
        }}
      >
        <ProofField overview={overview} />
        <TextField name="code" label={tr('Code from the app')} autoComplete="one-time-code" />
      </FormDialog>
      <FormDialog
        {...dialog('off')}
        title={tr('Turn off 2-step verification?')}
        description={tr('Your account will be protected by the first step alone.')}
        submitLabel={tr('Turn off')}
        destructive
        schema={both}
        defaultValues={{ currentPassword: '', code: '' }}
        onSubmit={async (input) => {
          await securityApi.turnOffTwoStep(input)
          await changed()
          toast.success(tr('2-step verification is off.'))
        }}
      >
        <ProofField overview={overview} />
        <TextField name="code" label={tr('Code from the app, or a recovery code')} autoComplete="one-time-code" />
      </FormDialog>
      <RecoveryCodes
        codes={codes}
        onDone={async () => {
          setCodes(null)
          await changed()
        }}
      />
    </>
  )
}
