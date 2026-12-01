// Stands in for the email the demo does not send. Shown only by the demo.
import { useQuery } from '@tanstack/react-query'
import { MailIcon } from 'lucide-react'
import { Link } from 'react-router-dom'

import { type LinkKind, demoLink } from '@/api/demo'

const what: Record<LinkKind, string> = { reset: 'Open the password link', invite: 'Open the invitation' }

/** `queryKey` begins the cache key, so that whatever refreshes that data refreshes the link too. */
export function DemoMail({ email, kind, none, queryKey = 'demo' }: { email: string; kind: LinkKind; none: string; queryKey?: string }) {
  const { data, isPending } = useQuery({ queryKey: [queryKey, 'demo-mail', kind, email], queryFn: () => demoLink(email, kind), gcTime: 0 })
  if (isPending) return null
  return (
    <div className="grid gap-1 rounded-lg border border-dashed border-warning bg-warning-soft p-3 text-sm">
      <p className="flex items-center gap-2 font-semibold text-warning-strong">
        <MailIcon className="size-4" aria-hidden />
        Demo: no email is sent
      </p>
      {data ? (
        <p>
          <Link to={data} className="font-medium text-primary-strong underline">{what[kind]}</Link>. It works in this browser tab.
        </p>
      ) : (
        <p>{none}</p>
      )}
    </div>
  )
}
