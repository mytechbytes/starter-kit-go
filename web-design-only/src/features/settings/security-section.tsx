import { useQueryClient } from '@tanstack/react-query'
import { PencilIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { profileApi } from '@/api'
import { token } from '@/api/client'
import { DesignOnly, notConnected } from '@/components/app/design-only'
import { FormDialog, PasswordField, TextField } from '@/components/app/form'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { farewellKey, sessionKey, useSession } from '@/auth/session'
import { profileKey } from '@/features/account/fields'
import { newPassword } from '@/features/auth/rules'
import { RowButton, bigSwitch } from '@/features/settings/edit-value'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

const current = z.string().min(1, 'Enter your current password.')
const emailRules = z.object({ email: z.email('Enter a valid email address.'), currentPassword: current })
const passwordRules = z
  .object({ currentPassword: current, newPassword, again: z.string() })
  .refine((v) => v.newPassword === v.again, { path: ['again'], message: 'The two passwords are not the same.' })

/** Ends the sign-in here after the account has gone, and says what happened. */
export function useLeave() {
  const client = useQueryClient()
  const navigate = useNavigate()
  return (notice: string) => {
    token.set(undefined)
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' })
    client.setQueryData(farewellKey, notice)
    client.setQueryData(sessionKey, null)
    navigate('/sign-in', { replace: true })
  }
}

export function SecuritySection() {
  const client = useQueryClient()
  const leave = useLeave()
  const { user, permissions } = useSession()
  const [open, setOpen] = useState<'email' | 'password' | 'deactivate' | null>(null)
  const dialog = (name: NonNullable<typeof open>) => ({ open: open === name, onOpenChange: (next: boolean) => setOpen(next ? name : null) })

  return (
    <SettingsPanel title="Security">
      <SettingRow
        title="Email address"
        description="The email address you sign in with."
        // Changing the address works. Only the label under it is drawn: no address is checked yet.
        value={
          <span className="grid justify-items-end">
            <span>{user.email}</span>
            <span className="text-sm text-warning-strong">Unverified (design only)</span>
          </span>
        }
      >
        <RowButton aria-label="Edit email address" onClick={() => setOpen('email')}>
          Edit
          <PencilIcon />
        </RowButton>
      </SettingRow>
      <SettingRow title="Password" description="Set a unique password to protect your account.">
        <RowButton onClick={() => setOpen('password')}>Change password</RowButton>
      </SettingRow>
      <SettingRow
        title="2-step verification"
        description="Make your account extra secure: along with your password, you enter a code."
        tag={<DesignOnly />}
      >
        {/* Stays off: turning it on would protect nothing. */}
        <Switch aria-label="2-step verification" className={bigSwitch} checked={false} onCheckedChange={notConnected} />
      </SettingRow>
      <SettingRow title="Restricted members" description="People who cannot contact you or see your activity." tag={<DesignOnly />} value="None" />
      <SettingRow title="Deactivate my account" description="You cannot sign in until an administrator enables the account again. Nothing is deleted.">
        <Button variant="ghost" onClick={() => setOpen('deactivate')}>Deactivate</Button>
      </SettingRow>
      <SettingRow title="Delete account" description="Removes your account and what belongs to it, for good.">
        <Link to="/settings/delete" className="px-2.5 text-sm font-medium text-destructive hover:underline" aria-label="Go to delete account">Delete</Link>
      </SettingRow>

      <FormDialog
        {...dialog('email')}
        title="Change your email"
        schema={emailRules}
        defaultValues={{ email: user.email, currentPassword: '' }}
        onSubmit={async (input) => {
          const saved = await profileApi.changeEmail(input)
          client.setQueryData(sessionKey, { user: saved, permissions })
          await client.invalidateQueries({ queryKey: profileKey })
          toast.success('Your email is changed.')
        }}
      >
        <TextField name="email" label="New email" type="email" autoComplete="email" />
        <PasswordField name="currentPassword" label="Current password" autoComplete="current-password" />
      </FormDialog>

      <FormDialog
        {...dialog('password')}
        title="Change password"
        submitLabel="Change password"
        schema={passwordRules}
        defaultValues={{ currentPassword: '', newPassword: '', again: '' }}
        onSubmit={async ({ currentPassword, newPassword }) => {
          await profileApi.changePassword({ currentPassword, newPassword })
          await client.invalidateQueries({ queryKey: profileKey })
          toast.success('Your password is changed.')
        }}
      >
        {/* Tells password managers which account this is. */}
        <input type="email" autoComplete="username" value={user.email} readOnly hidden />
        <PasswordField name="currentPassword" label="Current password" autoComplete="current-password" />
        <PasswordField name="newPassword" label="New password" autoComplete="new-password" description="At least 8 characters." />
        <PasswordField name="again" label="New password again" autoComplete="new-password" />
      </FormDialog>

      <FormDialog
        {...dialog('deactivate')}
        title="Deactivate your account?"
        description="You are signed out. An administrator can enable the account again."
        submitLabel="Deactivate"
        destructive
        schema={z.object({ currentPassword: current })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async ({ currentPassword }) => {
          await profileApi.deactivate(currentPassword)
          leave('Your account is deactivated.')
        }}
      >
        <PasswordField name="currentPassword" label="Current password" autoComplete="current-password" />
      </FormDialog>
    </SettingsPanel>
  )
}

export function DeleteSection() {
  const leave = useLeave()
  const [asking, setAsking] = useState(false)
  return (
    <SettingsPanel title="Delete account">
      <SettingRow title="Delete my account" description="Your account is removed for good. This cannot be undone. Export your data first if you want to keep it.">
        <Button variant="destructive" className="h-10 rounded-full px-5" onClick={() => setAsking(true)}>Delete my account</Button>
      </SettingRow>
      <FormDialog
        open={asking}
        onOpenChange={setAsking}
        title="Delete your account for good?"
        description="Enter your password to confirm. This cannot be undone."
        submitLabel="Delete account"
        destructive
        schema={z.object({ currentPassword: current })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async ({ currentPassword }) => {
          await profileApi.remove(currentPassword)
          leave('Your account is deleted.')
        }}
      >
        <PasswordField name="currentPassword" label="Current password" autoComplete="current-password" />
      </FormDialog>
    </SettingsPanel>
  )
}
