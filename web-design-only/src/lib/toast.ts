// Short messages in the corner. Usable from anywhere; <Toaster /> shows them.
import { Toast } from '@/components/ui/toast'

export const toasts = Toast.createToastManager()

export const toast = {
  info: (title: string) => toasts.add({ title, type: 'info' }),
  success: (title: string) => toasts.add({ title, type: 'success' }),
  error: (title: string) => toasts.add({ title, type: 'error', priority: 'high', timeout: 10_000 }),
}
