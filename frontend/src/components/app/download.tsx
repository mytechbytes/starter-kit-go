// Saving a file the server makes.
import { DownloadIcon } from 'lucide-react'
import { useState } from 'react'

import { Button } from '@/components/ui/button'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'
import { toast } from '@/lib/toast'

/**
 * The browser opens the address itself, so `check` asks the server about what is to be saved first: that renews a
 * sign-in about to run out, and says why if the file cannot be had.
 */
export function Download({ url, check, label = tr('Download PDF'), name, variant = 'outline', className }: {
  url: string
  check: () => Promise<unknown>
  label?: string
  /** What the button is called, where its words alone do not say which invoice. */
  name?: string
  variant?: 'outline' | 'ghost'
  className?: string
}) {
  const [busy, setBusy] = useState(false)
  return (
    <Button
      variant={variant}
      className={className}
      aria-label={name}
      disabled={busy}
      onClick={async () => {
        setBusy(true)
        try {
          await check()
          const link = document.createElement('a')
          link.href = url
          link.download = ''
          link.click()
        } catch (error) {
          toast.error(messageOf(error))
        } finally {
          setBusy(false)
        }
      }}
    >
      <DownloadIcon />
      {label}
    </Button>
  )
}
