import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { type Session, authApi, invitationApi } from '@/api'
import { Form, PasswordField, TextField } from '@/components/app/form'
import { Problem, Status } from '@/components/app/page'
import { Button, buttonVariants } from '@/components/ui/button'
import { Loading } from '@/auth/guards'
import { sessionKey, useSessionQuery } from '@/auth/session'
import { AuthLayout } from '@/features/auth/auth-layout'
import { useCheckedLink, useLinkToken } from '@/features/auth/link'
import { twice } from '@/features/auth/rules'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

const rules = twice.safeExtend({ name: z.string().trim().min(1, 'Enter your name.').max(80, 'Use at most 80 characters.') })

/** Someone is signed in already: they sign out first, so that nobody takes up an invitation as somebody else. */
function SignedInAlready({ session }: { session: Session }) {
  const client = useQueryClient()
  const [busy, setBusy] = useState(false)
  const leave = async () => {
    setBusy(true)
    try {
      await authApi.signOut()
    } catch (error) {
      toast.error(`You are signed out here, but the server did not confirm it: ${messageOf(error)}`)
    }
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' && q.queryKey[0] !== 'link' })
    client.setQueryData(sessionKey, null)
  }
  return (
    <>
      <p className="text-center">
        You are signed in as <strong>{session.user.email}</strong>.
      </p>
      <Button disabled={busy} onClick={() => void leave()}>Sign out and continue</Button>
      <Link to="/" className={buttonVariants({ variant: 'outline' })}>Stay signed in</Link>
    </>
  )
}

export default function AcceptInvitationPage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  const token = useLinkToken()
  const session = useSessionQuery()
  const link = useCheckedLink('invite', token, invitationApi.check)

  return (
    <AuthLayout
      title="Accept your invitation"
      description={link.data ? `For ${link.data.email}` : 'Set up your account.'}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">Go to sign in</Link>}
    >
      {link.expired ? (
        <Problem>This invitation has expired or was already used. Ask the person who invited you to send it again.</Problem>
      ) : link.error || session.error ? (
        <Problem retry={() => void Promise.all([link.refetch(), session.refetch()])}>{messageOf(link.error ?? session.error)}</Problem>
      ) : !link.data || session.data === undefined ? (
        <Loading />
      ) : session.data ? (
        <SignedInAlready session={session.data} />
      ) : (
        <>
          <p className="flex items-center justify-center gap-2">
            Your role: <Status tone="info">{link.data.roleName}</Status>
          </p>
          <Form
            schema={rules}
            defaultValues={{ name: link.data.name, password: '', again: '' }}
            submitLabel="Create my account"
            onSubmit={async ({ name, password }) => {
              const { user, permissions } = await invitationApi.accept({ token, name, password })
              client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' && q.queryKey[0] !== 'link' })
              // The session first, so that the next page finds it; leaving at once, so this one does not offer to sign out.
              client.setQueryData(sessionKey, { user, permissions })
              navigate('/', { replace: true })
              toast.success(`Welcome, ${user.name}.`)
            }}
          >
            <input type="email" autoComplete="username" value={link.data.email} readOnly hidden />
            <TextField name="name" label="Name" autoComplete="name" />
            <PasswordField name="password" label="Password" autoComplete="new-password" description="At least 8 characters." />
            <PasswordField name="again" label="Password again" autoComplete="new-password" />
          </Form>
        </>
      )}
    </AuthLayout>
  )
}
