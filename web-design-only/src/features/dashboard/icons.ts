// The names the server gives icons and colours, and what they look like here.
import { CircleCheckIcon, CloudUploadIcon, CreditCardIcon, ImageIcon, LayersIcon, type LucideIcon, RssIcon, ShoppingCartIcon, SparklesIcon, UserCheckIcon, UsersIcon } from 'lucide-react'

import type { Happening } from '@/components/dashboard/lists'

export const statIcons: Record<string, LucideIcon> = { image: ImageIcon, cart: ShoppingCartIcon, users: UsersIcon, layers: LayersIcon }

export const activityLooks: Record<string, { icon: LucideIcon; colour: Happening['colour'] }> = {
  upload: { icon: CloudUploadIcon, colour: 'primary' },
  purchase: { icon: CircleCheckIcon, colour: 'accent' },
  delivery: { icon: RssIcon, colour: 'secondary' },
  payment: { icon: CreditCardIcon, colour: 'tertiary' },
  approval: { icon: UserCheckIcon, colour: 'primary' },
}

/** For a name this application does not know yet. */
export const otherIcon = SparklesIcon
