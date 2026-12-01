// How hard a new password would be to guess, as a hint while typing. The server decides what is accepted.
import { useWatch } from 'react-hook-form'

import { cn } from '@/lib/utils'
import { msg, tr } from '@/lib/i18n'

const common = ['password', '12345678', 'qwerty', 'letmein', 'welcome', 'iloveyou', 'admin']

/** 0 (too short) to 4 (strong). Length counts for most; variety helps. */
export function strength(password: string): 0 | 1 | 2 | 3 | 4 {
  if (password.length < 8) return 0
  const lower = password.toLowerCase()
  if (common.some((word) => lower.includes(word)) || new Set(password).size < 5) return 1
  const kinds = [/[a-z]/, /[A-Z]/, /\d/, /[^A-Za-z0-9]/].filter((kind) => kind.test(password)).length
  const score = 1 + Number(password.length >= 12) + Number(password.length >= 16) + Number(kinds >= 3)
  return Math.min(4, score) as 1 | 2 | 3 | 4
}

const words = [msg('Too short'), 'Weak', 'Fair', 'Good', 'Strong']
const colours = ['bg-border', 'bg-destructive', 'bg-warning', 'bg-success', 'bg-success']

/** Put inside a form, naming its password field. */
export function PasswordStrength({ name = 'password' }: { name?: string }) {
  const value = (useWatch({ name }) as string | undefined) ?? ''
  if (!value) return null
  const score = strength(value)
  return (
    <div className="-mt-2 grid gap-1">
      <div aria-hidden className="grid grid-cols-4 gap-1">
        {[1, 2, 3, 4].map((step) => (
          <span key={step} className={cn('h-1.5 rounded-full', step <= score ? colours[score] : 'bg-border')} />
        ))}
      </div>
      <p role="status" className="text-xs text-muted-foreground">{tr('Password strength: {score}', { score: words[score] })}</p>
    </div>
  )
}
