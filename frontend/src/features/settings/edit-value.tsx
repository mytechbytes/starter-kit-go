// A settings row that shows a value and changes it in a dialog.
import { useState } from 'react'

import { FormDialog, SelectField, TextField } from '@/components/app/form'
import type { Option } from '@/components/app/select-one'
import { SettingRow } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { PencilIcon } from 'lucide-react'
import { z } from '@/lib/zod'
import { tr } from '@/lib/i18n'

/** A switch large enough for a settings row. */
export const bigSwitch = 'data-[size=default]:h-7 data-[size=default]:w-12 **:data-[slot=switch-thumb]:size-6 **:data-[slot=switch-thumb]:data-checked:translate-x-[1.3rem]'

/** The look of the round, outlined button at the end of a row, also for a link that looks like one. */
export const rowButton = 'h-10 rounded-full border-input bg-card px-5'

export function RowButton(props: React.ComponentProps<typeof Button>) {
  return <Button variant="outline" className={rowButton} {...props} />
}

export function ValueRow({ title, description, value, shown, rules, options, type, autoComplete, onSave }: {
  title: string
  description: string
  /** As the input holds it. */
  value: string
  /** As the row shows it, if not the same. */
  shown?: string
  rules: z.ZodType<unknown, string>
  options?: Option[]
  type?: 'email' | 'tel' | 'date' | 'number'
  autoComplete?: string
  /** Without it the value can only be read. */
  onSave?: (value: string) => Promise<unknown>
}) {
  const [editing, setEditing] = useState(false)
  return (
    <SettingRow title={title} description={description} value={shown ?? value}>
      {onSave && (
        <>
          <RowButton aria-label={tr('Edit {value}', { value: title.toLowerCase() })} onClick={() => setEditing(true)}>{tr('Edit')}<PencilIcon />
          </RowButton>
          <FormDialog
            open={editing}
            onOpenChange={setEditing}
            title={tr('Edit {value}', { value: title.toLowerCase() })}
            schema={z.object({ value: rules })}
            defaultValues={{ value }}
            onSubmit={(input) => onSave(input.value as string)}
          >
            {options ? <SelectField name="value" label={title} options={options} /> : <TextField name="value" label={title} type={type} autoComplete={autoComplete} />}
          </FormDialog>
        </>
      )}
    </SettingRow>
  )
}
