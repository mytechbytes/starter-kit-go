// How many of each a team may have: the same inputs for a plan and for teams on none. Left empty, there is no limit.
import { TextField } from '@/components/app/form'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { limitNames } from './model'

/** The highest of each; what is not named is at most 100,000. */
const highest: Record<string, number> = { storageMb: 1_000_000, apiRequests: 1_000_000_000 }

const asked: Record<string, string> = {
  members: msg('Enter 1 or more, or leave it empty.'),
  storageMb: msg('Enter a number from 0 to 1,000,000, or leave it empty.'),
  apiRequests: msg('Enter a number from 0 to 1,000,000,000, or leave it empty.'),
}

/** The owner is a member, so a team has room for one at least. */
export const limitRule = (what: string) =>
  z.string().trim().refine(
    (v) => v === '' || (/^\d{1,10}$/.test(v) && Number(v) <= (highest[what] ?? 100_000) && (what !== 'members' || Number(v) >= 1)),
    asked[what] ?? msg('Enter a number from 0 to 100,000, or leave it empty.'),
  )

export const limitValues = (limits: Record<string, number> = {}) =>
  Object.fromEntries(Object.keys(limitNames).map((what) => [what, limits[what]?.toString() ?? '']))

export const limitsFrom = (values: Record<string, string>) =>
  Object.fromEntries(Object.entries(values).filter(([, v]) => v !== '').map(([what, v]) => [what, Number(v)]))

export function LimitFields({ name, title }: { name: string; title?: string }) {
  return (
    <fieldset className="grid gap-3">
      <legend className="mb-1 text-sm font-medium">{title ?? tr('Limits')}</legend>
      <p className="text-sm text-muted-foreground">{tr('Leave one empty for no limit. A limit stops adding more; it takes nothing away.')}</p>
      <div className="grid gap-3 sm:grid-cols-2">
        {Object.entries(limitNames).map(([what, label]) => (
          <TextField key={what} name={`${name}.${what}`} label={tr('Most: {name}', { name: tr(label) })} inputMode="numeric" autoComplete="off" />
        ))}
      </div>
    </fieldset>
  )
}
