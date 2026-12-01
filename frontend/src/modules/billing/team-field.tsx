// Choosing a team to bill. With more teams than a list holds, they are narrowed by name.
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'

import { SelectField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { Field, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'

import { billingAdminApi } from './api'
import { billingKey } from './model'

const most = 100

export function TeamField({ name = 'teamId', chosen }: {
  name?: string
  /** A team already chosen, offered whatever the search finds. */
  chosen?: { value: string; label: string }
}) {
  const [search, setSearch] = useState('')
  const { data, error, refetch } = useQuery({
    queryKey: [billingKey, 'teams', search],
    queryFn: () => billingAdminApi.teams({ page: 1, pageSize: most, sort: 'name', search, filters: {} }),
    placeholderData: keepPreviousData,
  })
  const options = (data?.items ?? []).map((t) => ({ value: t.id, label: `${t.name} (${t.ownerName})` }))
  if (chosen && !options.some((o) => o.value === chosen.value)) options.unshift(chosen)
  return (
    <>
      {error && <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>}
      {(search !== '' || (data?.total ?? 0) > most) && (
        <Field>
          <FieldLabel htmlFor="find-team">{tr('Find a team')}</FieldLabel>
          <Input id="find-team" type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={tr('Part of its name')} />
        </Field>
      )}
      <SelectField name={name} label={tr('Team')} options={options} />
    </>
  )
}
