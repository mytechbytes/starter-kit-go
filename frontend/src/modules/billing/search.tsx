// Invoices among what a search finds.
import { ReceiptTextIcon } from 'lucide-react'

import type { SearchKind } from '@/core/module'
import { msg, tr } from '@/lib/i18n'
import { money } from '@/lib/money'
import { z } from '@/lib/zod'

import { invoiceStanding } from './model'
import { invoiceStatus } from './schema'

const found = z.array(z.object({
  id: z.string(), number: z.string().nullable(), teamId: z.string(), teamName: z.string(), status: invoiceStatus,
  totalMinor: z.number(), currency: z.string(), administration: z.boolean(),
}))

export const invoiceSearch: SearchKind = {
  key: 'invoices',
  heading: msg('Invoices'),
  choices: (records) => (found.safeParse(records).data ?? []).map((i) => ({
    key: `invoice-${i.id}`,
    to: i.administration ? `/admin/billing/invoices/${i.id}` : `/teams/${i.teamId}/billing/invoices/${i.id}`,
    icon: ReceiptTextIcon,
    title: i.number ?? tr('Draft'),
    detail: [i.teamName, money(i.totalMinor, i.currency), tr(invoiceStanding[i.status][1])].join(' · '),
  })),
}
