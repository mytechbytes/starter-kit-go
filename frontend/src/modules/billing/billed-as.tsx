// Who a team is billed as: what its invoices say, and where it is, which decides the tax.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useWatch } from 'react-hook-form'

import { FormDialog, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { countryName, countryOptions } from '@/features/auth/countries'
import { RowButton } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type BillingDetails, billingApi } from './api'
import { billingKey, useGstStates } from './model'

const rules = z.object({
  legalName: z.string().trim().max(100, msg('Use at most 100 characters.')),
  address: z.string().trim().max(300, msg('Use at most 300 characters.')),
  country: z.string(),
  state: z.string(),
  taxId: z.string().trim().max(30, msg('Use at most 30 characters.')),
})

/** The state is asked in India only. */
function IndianState({ states }: { states: { code: string; name: string }[] }) {
  const country = useWatch({ name: 'country' })
  if (country !== 'IN') return null
  return <SelectField name="state" label={tr('State')} options={states.map((s) => ({ value: s.code, label: `${s.code} · ${tr(s.name)}` }))} />
}

export function BilledAs({ teamId, mayChange }: { teamId: string; mayChange: boolean }) {
  const client = useQueryClient()
  const key = [billingKey, 'team', teamId, 'details']
  const { data, error, refetch } = useQuery({ queryKey: key, queryFn: () => billingApi.details(teamId) })
  const [open, setOpen] = useState(false)
  const states = useGstStates()
  const place = (d: BillingDetails) => {
    const state = states.data?.find((s) => s.code === d.state)
    return [state && tr(state.name), d.country && countryName(d.country)].filter(Boolean).join(', ')
  }
  return (
    <Card>
      <CardContent>
        <SettingsPanel title={tr('Billed to')} note={tr('What your invoices say. Invoices already issued keep what they say.')}>
          {error ? (
            <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
          ) : !data ? (
            <Skeleton className="h-24" />
          ) : (
            <>
              <SettingRow title={tr('Name')} description={data.legalName || tr('The team’s name.')} />
              <SettingRow title={tr('Address')} description={[data.address, place(data)].filter(Boolean).join(' · ') || tr('Not given.')} />
              <SettingRow title={tr('Tax ID')} description={data.taxId || tr('Not given.')}>
                {mayChange && <RowButton aria-label={tr('Edit billing details')} onClick={() => setOpen(true)}>{tr('Edit')}</RowButton>}
              </SettingRow>
              <FormDialog
                open={open}
                onOpenChange={setOpen}
                title={tr('Billing details')}
                schema={rules}
                defaultValues={data}
                onSubmit={async (input) => {
                  const saved = await billingApi.saveDetails(teamId, { ...input, state: input.country === 'IN' ? input.state : '' })
                  client.setQueryData(key, saved)
                  toast.success(tr('The billing details are saved.'))
                }}
              >
                <TextField name="legalName" label={tr('Name on invoices')} autoComplete="organization" description={tr('Left empty, the team’s name.')} />
                <TextAreaField name="address" label={tr('Address')} rows={3} />
                <SelectField name="country" label={tr('Country')} options={countryOptions()} />
                <IndianState states={states.data ?? []} />
                <TextField name="taxId" label={tr('Tax ID')} autoComplete="off" description={tr('In India, your GSTIN.')} />
              </FormDialog>
            </>
          )}
        </SettingsPanel>
      </CardContent>
    </Card>
  )
}
