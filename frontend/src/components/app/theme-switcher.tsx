import { MonitorIcon, MoonIcon, SunIcon } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { type ThemeChoice, useThemeChoice } from '@/lib/theme'
import { msg, tr } from '@/lib/i18n'

const choices = [
  { value: 'light', label: msg('Light'), icon: SunIcon },
  { value: 'dark', label: msg('Dark'), icon: MoonIcon },
  { value: 'system', label: msg('System'), icon: MonitorIcon },
] as const

export function ThemeSwitcher() {
  const [choice, choose] = useThemeChoice()
  const current = choices.find((c) => c.value === choice) ?? choices[2]
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-lg" aria-label={tr('Theme: {label}', { label: tr(current.label) })} />}>
        <current.icon className="text-neutral" aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-36">
        <DropdownMenuRadioGroup value={choice} onValueChange={(value) => choose(value as ThemeChoice)}>
          {choices.map(({ value, label, icon: Icon }) => (
            <DropdownMenuRadioItem key={value} value={value} closeOnClick>
              <Icon aria-hidden />
              {tr(label)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
