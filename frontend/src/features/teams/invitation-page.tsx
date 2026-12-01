// The page an invitation's link opens. Someone with an account signs in and accepts; someone without one creates it
// here. The link's token stays after the "#" of the address and goes to the server only in a request's body.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { type AuthConfig, type Session, type TeamOffer, authApi, secondStepApi, teamLinkApi, teamsApi } from '@/api'
import { Loading } from '@/auth/guards'
import { sessionKey, useSessionQuery } from '@/auth/session'
import { confirm } from '@/components/app/confirm'
import { Form, PasswordField, TextField } from '@/components/app/form'
import { Problem, Status } from '@/components/app/page'
import { Button, buttonVariants } from '@/components/ui/button'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { ExtraFields, NameFields, TermsField, detailRules, emptyDetails } from '@/features/auth/details-fields'
import { useCheckedLink, useLinkToken } from '@/features/auth/link'
import { PasswordStrength } from '@/features/auth/password-strength'
import { newPassword } from '@/features/auth/rules'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr, trx } from '@/lib/i18n'

/** Takes a person who has just joined into the team: it becomes their current one. */
function useArrive(offer: TeamOffer) {
  const client = useQueryClient()
  const navigate = useNavigate()
  return async (signedIn?: Session) => {
    // Should switching fail they are in the team all the same, and signed in.
    const session = await teamsApi.switchTo(offer.teamId).catch(() => signedIn)
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' && q.queryKey[0] !== 'link' })
    if (session) client.setQueryData(sessionKey, session)
    else await client.invalidateQueries({ queryKey: sessionKey })
    navigate(`/teams/${offer.teamId}`, { replace: true })
    toast.success(tr('You joined {teamName}.', { teamName: offer.teamName }))
  }
}

function useLeaveSession() {
  const client = useQueryClient()
  return async () => {
    try {
      await authApi.signOut()
    } catch (error) {
      toast.error(tr('You are signed out here, but the server did not confirm it: {reason}', { reason: messageOf(error) }))
    }
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' && q.queryKey[0] !== 'link' })
    client.setQueryData(sessionKey, null)
  }
}

function SignedInAs({ session, offer, token }: { session: Session; offer: TeamOffer; token: string }) {
  const arrive = useArrive(offer)
  const leave = useLeaveSession()
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const invited = session.user.email?.toLowerCase() === offer.email.toLowerCase()
  const run = (work: () => Promise<unknown>) => async () => {
    setBusy(true)
    setProblem('')
    try {
      await work()
    } catch (error) {
      setProblem(messageOf(error))
    }
    setBusy(false)
  }
  return (
    <>
      <p className="text-center">
        {trx('You are signed in as {email}.', { email: <strong>{session.user.email ?? session.user.name}</strong> })}
      </p>
      {problem && <Problem>{problem}</Problem>}
      {invited ? (
        <Button
          disabled={busy}
          onClick={run(async () => {
            await teamLinkApi.accept(token)
            await arrive()
          })}
        >{tr('Accept invitation')}</Button>
      ) : (
        <>
          <p className="text-center">{tr('This invitation is for another address. Sign out to answer it.')}</p>
          <Button disabled={busy} onClick={run(leave)}>{tr('Sign out and continue')}</Button>
          <Link to="/" className={buttonVariants({ variant: 'outline' })}>{tr('Stay signed in')}</Link>
        </>
      )}
    </>
  )
}

const password = z.object({ password: z.string().min(1, msg('Enter your password.')) })
const code = z.object({ code: z.string().trim().min(6, msg('Enter the code.')) })

function SignInToAccept({ offer, token }: { offer: TeamOffer; token: string }) {
  const arrive = useArrive(offer)
  const client = useQueryClient()
  const [secondStep, setSecondStep] = useState(false)

  const accept = async (session: Session) => {
    try {
      await teamLinkApi.accept(token)
    } catch (error) {
      // Signed in, though not joined: the page then says as whom, and offers to try again.
      client.setQueryData(sessionKey, session)
      toast.error(messageOf(error))
      return
    }
    await arrive(session)
  }

  if (secondStep) {
    return (
      <Form
        key="code"
        schema={code}
        defaultValues={{ code: '' }}
        submitLabel={tr('Verify and accept')}
        onSubmit={async (input) => {
          const result = await secondStepApi.verify(input.code)
          if (result.session) await accept(result.session)
        }}
      >
        <TextField name="code" label={tr('Code')} autoComplete="one-time-code" description={tr('From your authenticator app, or a recovery code.')} autoFocus />
      </Form>
    )
  }
  return (
    <>
      <Form
        key="password"
        schema={password}
        defaultValues={{ password: '' }}
        submitLabel={tr('Sign in and accept')}
        onSubmit={async (input) => {
          const result = await authApi.signIn({ email: offer.email, password: input.password })
          if (result.status === 'mfa_required') setSecondStep(true)
          else if (result.session) await accept(result.session)
        }}
      >
        <TextField name="email" label={tr('Email')} type="email" autoComplete="username" value={offer.email} readOnly />
        <PasswordField name="password" label={tr('Password')} autoComplete="current-password" />
      </Form>
      <p className="text-center text-sm text-muted-foreground">
        {trx('Sign in another way? {link}, then open the link in your email again.', { link: <Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Sign in')}</Link> })}
      </p>
    </>
  )
}

function Register({ offer, token, config }: { offer: TeamOffer; token: string; config: AuthConfig }) {
  const arrive = useArrive(offer)
  if (!config.allowRegistration) {
    return <p className="text-center">{tr('Registration is closed. Ask an administrator for an account with this address, then open the link again.')}</p>
  }
  const required = config.requiredFields
  // The address is the invitation's, so it is not asked for.
  const rules = detailRules(required.filter((f) => f !== 'email'), false)
    .safeExtend({ password: newPassword, again: z.string() })
    .refine((v) => v.password === v.again, { path: ['again'], message: tr('The two passwords are not the same.') })
  return (
    <Form
      schema={rules}
      defaultValues={{ ...emptyDetails, password: '', again: '' }}
      submitLabel={tr('Create account and join')}
      onSubmit={async ({ again: _, ...input }) => {
        const result = await teamLinkApi.register({ ...input, email: offer.email, token })
        await arrive(result.session)
      }}
    >
      <input type="email" autoComplete="username" value={offer.email} readOnly hidden />
      <NameFields />
      <PasswordField name="password" label={tr('Password')} autoComplete="new-password" description={tr('At least 8 characters.')} />
      <PasswordStrength />
      <PasswordField name="again" label={tr('Password again')} autoComplete="new-password" />
      <ExtraFields required={required} />
      <TermsField />
    </Form>
  )
}

export default function TeamInvitationPage() {
  const token = useLinkToken()
  const session = useSessionQuery()
  const link = useCheckedLink('team-invite', token, teamLinkApi.check)
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  const [declined, setDeclined] = useState(false)

  const decline = async (offer: TeamOffer) => {
    const sure = await confirm({
      title: tr('Decline this invitation?'),
      description: tr('You will not join {teamName}. They can invite you again.', { teamName: offer.teamName }),
      action: tr('Decline'),
      destructive: true,
    })
    if (!sure) return
    try {
      await teamLinkApi.reject(token)
      setDeclined(true)
    } catch (error) {
      toast.error(messageOf(error))
    }
  }

  const offer = link.data
  const failed = link.error ?? session.error ?? config.error
  return (
    <AuthLayout
      title={offer ? tr('Join {teamName}', { teamName: offer.teamName }) : tr('Team invitation')}
      description={offer ? tr('{invitedBy} invited {email}', { invitedBy: offer.invitedBy, email: offer.email }) : tr('From the link in your email.')}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Go to sign in')}</Link>}
    >
      {declined ? (
        <Notice>{tr('You declined the invitation. Nothing else changed.')}</Notice>
      ) : link.expired ? (
        <Problem>{tr('This invitation has expired, was withdrawn or was already used. Ask the person who invited you to send it again.')}</Problem>
      ) : failed ? (
        <Problem retry={() => void Promise.all([link.refetch(), session.refetch(), config.refetch()])}>{messageOf(failed)}</Problem>
      ) : !offer || session.data === undefined || !config.data ? (
        <Loading />
      ) : (
        <>
          <p className="flex items-center justify-center gap-2">
            {trx('Your role: {role}', { role: <Status tone="info">{tr(offer.roleName)}</Status> })}
          </p>
          {session.data ? (
            <SignedInAs session={session.data} offer={offer} token={token} />
          ) : offer.hasAccount ? (
            <SignInToAccept offer={offer} token={token} />
          ) : (
            <Register offer={offer} token={token} config={config.data} />
          )}
          <Button variant="ghost" onClick={() => void decline(offer)}>{tr('Decline invitation')}</Button>
        </>
      )}
    </AuthLayout>
  )
}
