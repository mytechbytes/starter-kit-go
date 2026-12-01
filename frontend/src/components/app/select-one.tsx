import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { tr } from '@/lib/i18n'

export interface Option {
  value: string
  label: string
}

/** A drop-down of fixed choices. */
export function SelectOne({ label, value, options, onChange, size, disabled, ...trigger }: {
  label: string
  value: string
  options: Option[]
  onChange: (value: string) => void
  size?: 'sm' | 'default'
  disabled?: boolean
  id?: string
  ref?: React.Ref<HTMLButtonElement>
  onBlur?: () => void
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}) {
  return (
    <Select items={options.map((o) => ({ ...o, label: tr(o.label) }))} value={value} onValueChange={(next) => onChange(next ?? '')} disabled={disabled}>
      <SelectTrigger aria-label={label} size={size} className={size === 'sm' ? 'bg-card' : 'w-full'} {...trigger}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false}>
        {options.map((o) => (
          <SelectItem key={o.value} value={o.value}>{tr(o.label)}</SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
