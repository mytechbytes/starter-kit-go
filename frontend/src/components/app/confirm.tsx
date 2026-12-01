// "Are you sure?". `await confirm({...})` anywhere; <ConfirmDialog /> is in the page once.
import { create } from 'zustand'

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { tr } from '@/lib/i18n'

export interface Question {
  title: string
  description: string
  /** The button that goes ahead, such as "Delete". */
  action: string
  /** Red, for what takes something away. */
  destructive?: boolean
}

interface Asked extends Question {
  answer: (yes: boolean) => void
}

const useAsked = create<{ asked: Asked | null; open: boolean }>()(() => ({ asked: null, open: false }))

export function confirm(question: Question) {
  useAsked.getState().asked?.answer(false)
  return new Promise<boolean>((answer) => useAsked.setState({ asked: { ...question, answer }, open: true }))
}

export function ConfirmDialog() {
  const { asked, open } = useAsked()
  const close = (yes: boolean) => {
    asked?.answer(yes)
    // The words stay while the dialog fades out.
    useAsked.setState({ asked: asked && { ...asked, answer: () => {} }, open: false })
  }
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && close(false)}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{asked?.title}</AlertDialogTitle>
          <AlertDialogDescription>{asked?.description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{tr('Cancel')}</AlertDialogCancel>
          <AlertDialogAction variant={asked?.destructive ? 'destructive' : 'default'} onClick={() => close(true)}>
            {asked?.action}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
