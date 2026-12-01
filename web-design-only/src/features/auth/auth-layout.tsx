import { CircleCheckIcon } from 'lucide-react'
import type { ReactNode } from 'react'

import { app } from '@/app.config'
import { Card, CardContent } from '@/components/ui/card'

export function AuthLayout({ title, description, children, footer }: { title: string; description: string; children: ReactNode; footer?: ReactNode }) {
  return (
    <main className="grid min-h-svh place-items-center bg-linear-to-br from-primary-soft via-background to-success-soft p-4">
      <div className="grid w-full max-w-sm gap-6">
        <div className="flex items-center justify-center gap-3">
          <span className="grid size-10 place-items-center rounded-xl bg-sidebar-primary text-sidebar-primary-foreground">
            <app.logo className="size-5" aria-hidden />
          </span>
          <span className="text-lg font-bold tracking-tight uppercase">{app.name}</span>
        </div>
        <Card className="py-6">
          <CardContent className="grid gap-5 px-6">
            <div className="grid gap-1 text-center">
              <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
              <p className="text-muted-foreground">{description}</p>
            </div>
            {children}
          </CardContent>
        </Card>
        {footer && <div className="text-center text-sm text-muted-foreground">{footer}</div>}
      </div>
    </main>
  )
}

/** Something that went well. */
export function Notice({ children }: { children: ReactNode }) {
  return (
    <div role="status" className="flex items-start gap-2 rounded-lg bg-success-soft p-3 text-sm text-success-strong">
      <CircleCheckIcon className="mt-0.5 size-4 shrink-0" aria-hidden />
      <span>{children}</span>
    </div>
  )
}
