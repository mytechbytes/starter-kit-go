import { useQuery } from '@tanstack/react-query'
import { PencilIcon, PlusIcon } from 'lucide-react'
import { useState } from 'react'

import { type Language, translationsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { FormDialog, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { bigSwitch } from '@/features/settings/edit-value'
import { platformNames, translationsKey, useWordingChanged } from '@/features/translations/model'
import { messageOf, number } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

const name = z.string().trim().min(1, msg('Enter a name.')).max(60, msg('Use at most 60 characters.'))
const newLanguage = z.object({
  code: z.string().trim().regex(/^[a-z]{2,3}(-[A-Z]{2})?$/, msg('Enter a language code such as ta or pt-BR.')),
  name,
  nativeName: name,
})

function Row({ language, mayChange }: { language: Language; mayChange: boolean }) {
  const changed = useWordingChanged()
  // What was just chosen shows while it is saved; a refusal puts it back.
  const [saving, setSaving] = useState<boolean | null>(null)
  const [editing, setEditing] = useState(false)
  const progress = language.progress
    .filter((p) => p.total > 0)
    .map((p) => tr('{platform}: {translated} of {total}', { platform: tr(platformNames[p.platform]), translated: number(p.translated), total: number(p.total) }))
    .join(' · ')
  const offer = async (enabled: boolean) => {
    setSaving(enabled)
    try {
      await translationsApi.change(language.code, { name: language.name, nativeName: language.nativeName, enabled })
      await changed()
    } catch (error) {
      toast.error(messageOf(error))
    }
    setSaving(null)
  }
  return (
    <SettingRow title={`${language.nativeName} (${language.code})`} description={progress || language.name}>
      {saving !== null && <Spinner />}
      <Switch
        aria-label={tr('Offer {name}', { name: language.name })}
        className={bigSwitch}
        checked={saving ?? language.enabled}
        disabled={!mayChange || saving !== null || language.code === 'en'}
        onCheckedChange={(on) => void offer(on)}
      />
      {mayChange && (
        <Button variant="ghost" size="icon-sm" aria-label={tr('Rename {name}', { name: language.name })} onClick={() => setEditing(true)}>
          <PencilIcon />
        </Button>
      )}
      <FormDialog
        open={editing}
        onOpenChange={setEditing}
        title={tr('Rename {name}', { name: language.name })}
        schema={z.object({ name, nativeName: name })}
        defaultValues={{ name: language.name, nativeName: language.nativeName }}
        onSubmit={async (values) => {
          await translationsApi.change(language.code, { ...values, enabled: language.enabled })
          toast.success(tr('Saved {name}.', { name: values.name }))
          await changed()
        }}
      >
        <TextField name="name" label={tr('Name in English')} />
        <TextField name="nativeName" label={tr('Name in its own writing')} />
      </FormDialog>
    </SettingRow>
  )
}

export function LanguagesSection() {
  const mayChange = useCan()(may.updateTranslations)
  const changed = useWordingChanged()
  const [adding, setAdding] = useState(false)
  const { data, error, refetch } = useQuery({ queryKey: [...translationsKey, 'languages'], queryFn: async () => (await translationsApi.languages()).items })
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!data) return <Skeleton className="h-60" />
  return (
    <Card>
      <CardContent className="grid gap-4">
        <SettingsPanel title={tr('Languages on offer')} note={tr('A language switched on appears in the language menu. Texts it lacks show in English.')}>
          {data.map((language) => <Row key={language.code} language={language} mayChange={mayChange} />)}
        </SettingsPanel>
        {mayChange && (
          <Button variant="outline" className="justify-self-start" onClick={() => setAdding(true)}>
            <PlusIcon />
            {tr('Add language')}
          </Button>
        )}
        <FormDialog
          open={adding}
          onOpenChange={setAdding}
          title={tr('Add language')}
          description={tr('It starts switched off, so that its texts can be written first.')}
          submitLabel={tr('Add')}
          schema={newLanguage}
          defaultValues={{ code: '', name: '', nativeName: '' }}
          onSubmit={async (values) => {
            await translationsApi.add(values)
            toast.success(tr('Added {name}.', { name: values.name }))
            await changed()
          }}
        >
          <TextField name="code" label={tr('Code')} description={tr('Such as ta for Tamil, or pt-BR.')} />
          <TextField name="name" label={tr('Name in English')} />
          <TextField name="nativeName" label={tr('Name in its own writing')} />
        </FormDialog>
      </CardContent>
    </Card>
  )
}
