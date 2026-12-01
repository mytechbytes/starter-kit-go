// How what happened looks: by the part of the application it happened in, which an action's name starts with.
import { CreditCardIcon, type LucideIcon, SettingsIcon, ShieldCheckIcon, SparklesIcon, UserCheckIcon, UsersIcon } from 'lucide-react'

import type { Happening } from '@/components/dashboard/lists'

type Look = { icon: LucideIcon; colour: Happening['colour'] }

const looks: Record<string, Look> = {
  billing: { icon: CreditCardIcon, colour: 'tertiary' },
  team: { icon: UsersIcon, colour: 'secondary' },
  user: { icon: UserCheckIcon, colour: 'primary' },
  role: { icon: ShieldCheckIcon, colour: 'accent' },
  settings: { icon: SettingsIcon, colour: 'secondary' },
}

export const lookOf = (action: string): Look => looks[action.split('.')[0]] ?? { icon: SparklesIcon, colour: 'primary' }
