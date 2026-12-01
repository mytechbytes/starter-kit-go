import { LanguagesIcon } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useChooseLanguage, useOfferedLanguages } from '@/features/language/model'
import { currentLanguage, tr } from '@/lib/i18n'

/** Choosing the language, offered only where there is a choice. */
export function LanguageSwitcher() {
  const choose = useChooseLanguage()
  const languages = useOfferedLanguages().data?.languages ?? []
  if (languages.length < 2) return null
  const current = languages.find((l) => l.code === currentLanguage())
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-lg" aria-label={tr('Language: {name}', { name: current?.nativeName ?? currentLanguage() })} />}>
        <LanguagesIcon className="text-neutral" aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-40">
        <DropdownMenuRadioGroup value={currentLanguage()} onValueChange={(code) => void choose(code as string)}>
          {languages.map((l) => (
            <DropdownMenuRadioItem key={l.code} value={l.code} lang={l.code} closeOnClick>
              {l.nativeName}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
