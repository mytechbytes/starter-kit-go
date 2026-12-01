// Base UI's toast with DocsBuddy's look. Used instead of Sonner, which adds a <style> element that the server's
// Content-Security-Policy refuses.
import { Toast } from '@base-ui/react/toast'
import { CircleCheckIcon, InfoIcon, OctagonXIcon, XIcon } from 'lucide-react'

import { Button } from '@/components/ui/button'

function ToastList() {
  const { toasts } = Toast.useToastManager()
  return toasts.map((item) => (
    <Toast.Root
      key={item.id}
      toast={item}
      className="flex w-full items-start gap-2 rounded-lg bg-popover p-3 text-sm text-popover-foreground shadow-lg ring-1 ring-foreground/10 data-ending-style:opacity-0"
    >
      {item.type === 'error' ? (
        <OctagonXIcon className="mt-0.5 size-4 shrink-0 text-destructive" aria-hidden />
      ) : item.type === 'info' ? (
        <InfoIcon className="mt-0.5 size-4 shrink-0 text-primary-strong" aria-hidden />
      ) : (
        <CircleCheckIcon className="mt-0.5 size-4 shrink-0 text-success-strong" aria-hidden />
      )}
      <Toast.Content className="flex-1">
        <Toast.Title />
      </Toast.Content>
      <Toast.Close render={<Button variant="ghost" size="icon-xs" aria-label="Dismiss" />}>
        <XIcon />
      </Toast.Close>
    </Toast.Root>
  ))
}

function Toaster({ manager }: { manager: ReturnType<typeof Toast.createToastManager> }) {
  return (
    <Toast.Provider toastManager={manager}>
      <Toast.Portal>
        <Toast.Viewport className="fixed right-4 bottom-4 z-100 flex w-[min(24rem,calc(100vw-2rem))] flex-col gap-2">
          <ToastList />
        </Toast.Viewport>
      </Toast.Portal>
    </Toast.Provider>
  )
}

export { Toast, Toaster }
