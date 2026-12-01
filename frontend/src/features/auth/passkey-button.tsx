// Signing in with a passkey, from the sign-in page or as the second step.
import { FingerprintIcon } from 'lucide-react'
import { useState } from 'react'

import { type AuthResult, type PasskeyCeremony } from '@/api'
import { Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { useEnter } from '@/features/auth/use-enter'
import { messageOf } from '@/lib/format'
import { passkeys } from '@/lib/passkeys'

/** Shown only where the browser knows passkeys. `ask` gets the server's question, `send` takes the answer to it. */
export function PasskeyButton({ label, ask, send }: {
  label: string
  ask: () => Promise<PasskeyCeremony>
  send: (answer: { ceremony: string; credential: unknown }) => Promise<AuthResult>
}) {
  const enter = useEnter()
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  if (!passkeys.supported()) return null
  return (
    <div className="grid gap-3">
      {problem && <Problem>{problem}</Problem>}
      <Button
        type="button"
        variant="outline"
        disabled={busy}
        onClick={async () => {
          setBusy(true)
          setProblem('')
          try {
            const question = await ask()
            enter(await send({ ceremony: question.ceremony, credential: await passkeys.get(question.options) }))
          } catch (error) {
            setProblem(messageOf(error))
          }
          setBusy(false)
        }}
      >
        {busy ? <Spinner /> : <FingerprintIcon />}
        {label}
      </Button>
    </div>
  )
}
