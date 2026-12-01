// Every text of one program in one language, as administrators read and change it.
import { useQuery } from '@tanstack/react-query'
import { DownloadIcon, PencilIcon, Trash2Icon, Undo2Icon, UploadIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import { type Platform, type Translation, translationsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { confirm } from '@/components/app/confirm'
import { FormDialog, TextAreaField, TextField } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { SelectOne } from '@/components/app/select-one'
import { Button } from '@/components/ui/button'
import { platformOptions, stateNames, translationsKey, useWordingChanged } from '@/features/translations/model'
import { count, messageOf } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

const isPlatform = (value: string | null): value is Platform => value === 'web' || value === 'mobile' || value === 'server'
const wordingRule = z.string().trim().min(1, msg('Enter the wording.')).max(2000, msg('Use at most 2,000 characters.'))

const columns = [
  { id: 'key', label: msg('English'), sortable: true, always: true, cell: (t: Translation) => (
    <div className="grid gap-0.5 whitespace-normal break-words">
      <span>{t.english}</span>
      {t.key !== t.english && <code className="text-xs text-muted-foreground">{t.key}</code>}
    </div>
  ) },
  { id: 'value', label: msg('Translation'), cell: (t: Translation) => <span className="whitespace-normal break-words">{t.value || '—'}</span> },
  { id: 'state', label: msg('Status'), cell: (t: Translation) => <Status tone={stateNames[t.state][0]}>{stateNames[t.state][1]}</Status> },
]

/** Saves text as a file of the reader's own. */
function saveFile(name: string, text: string) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([text], { type: 'application/json' }))
  link.download = name
  link.click()
  URL.revokeObjectURL(link.href)
}

/** The texts a chosen file holds: the form Export writes, or a plain object of keys and texts. */
export function readTexts(content: string): Record<string, string> | null {
  try {
    const data: unknown = JSON.parse(content)
    const texts = data && typeof data === 'object' && 'messages' in data ? data.messages : data
    if (!texts || typeof texts !== 'object' || Array.isArray(texts)) return null
    const entries = Object.entries(texts)
    return entries.length > 0 && entries.every(([, value]) => typeof value === 'string') ? (Object.fromEntries(entries) as Record<string, string>) : null
  } catch {
    return null
  }
}

export function TextsSection({ above }: { above: React.ReactNode }) {
  const [address, setAddress] = useSearchParams()
  const mayChange = useCan()(may.updateTranslations)
  const changed = useWordingChanged()
  const languages = useQuery({ queryKey: [...translationsKey, 'languages'], queryFn: async () => (await translationsApi.languages()).items })
  const asked = address.get('platform')
  const platform: Platform = isPlatform(asked) ? asked : 'web'
  const language = address.get('language') ?? languages.data?.find((l) => l.code !== 'en')?.code ?? 'en'
  const [editing, setEditing] = useState<Translation | null>(null)
  const [adding, setAdding] = useState(false)
  const file = useRef<HTMLInputElement>(null)

  // A different program or language starts at its first page, with nothing searched for.
  const choose = (name: 'platform' | 'language', value: string) => setAddress({ platform, language, [name]: value }, { replace: true })

  const list = defineList<Translation>({
    key: `translations:${platform}:${language}`,
    fetch: (params) => translationsApi.list({ ...params, filters: { ...params.filters, platform, language } }),
    id: (t) => t.key,
    name: (t) => t.english,
    defaultSort: 'key',
    search: tr('Search keys and texts'),
    empty: platform === 'mobile' ? tr('No texts yet. Add the first one the mobile app needs.') : tr('Nothing yet.'),
    columns,
    filters: [{ name: 'state', label: tr('Status'), options: Object.entries(stateNames).map(([value, [, label]]) => ({ value, label })) }],
    actions: mayChange
      ? [
          { id: 'edit', label: tr('Edit'), icon: PencilIcon, run: ([t]) => setEditing(t) },
          {
            id: 'reset', label: tr('Undo the change'), icon: Undo2Icon, destructive: true,
            available: (t) => t.updatedAt !== null && t.shipped !== '',
            confirm: () => ({ title: tr('Use the built-in wording?'), description: tr('Your wording of this text is thrown away.'), action: tr('Use built-in') }),
            run: async ([t]) => { await translationsApi.reset({ platform, language, key: t.key }); await changed() },
            done: () => tr('The built-in wording is in use.'),
          },
          {
            id: 'clear', label: tr('Remove translation'), icon: Trash2Icon, destructive: true,
            available: (t) => t.updatedAt !== null && t.shipped === '',
            confirm: () => ({ title: tr('Remove this translation?'), description: platform === 'mobile' && language === 'en' ? tr('The key is removed from every language.') : tr('The English shows instead.'), action: tr('Remove') }),
            // A key an administrator added goes altogether when its English goes.
            run: async ([t]) => { await translationsApi.reset({ platform, ...(platform === 'mobile' && language === 'en' ? {} : { language }), key: t.key }); await changed() },
            done: () => tr('The translation is removed.'),
          },
        ]
      : undefined,
  })

  const download = async () => {
    try {
      const data = await translationsApi.export({ platform, language })
      saveFile(`${platform}.${language}.json`, `${JSON.stringify(data, null, 2)}\n`)
    } catch (error) {
      toast.error(messageOf(error))
    }
  }

  const upload = async (chosen: File) => {
    const messages = readTexts(await chosen.text())
    if (!messages) return toast.error(tr('This file does not hold texts: it must be a JSON object of keys and texts.'))
    const amount = count(Object.keys(messages).length, 'text')
    if (!(await confirm({ title: tr('Import {amount}?', { amount }), description: tr('Wording already there is replaced. Nothing changes if any entry is wrong.'), action: tr('Import') }))) return
    try {
      const { imported } = await translationsApi.import({ platform, language, messages })
      toast.success(tr('Imported {amount}.', { amount: count(imported, 'text') }))
    } catch (error) {
      toast.error(messageOf(error))
    }
    await changed()
  }

  return (
    <ListPage
      // Search and ticks belong to one program and language.
      key={list.key}
      above={
        <>
          {above}
          <div className="flex flex-wrap items-center gap-2">
            <SelectOne label={tr('Program')} value={platform} options={platformOptions} onChange={(value) => choose('platform', value)} size="sm" />
            <SelectOne
              label={tr('Language of the texts')}
              value={language}
              options={(languages.data ?? []).map((l) => ({ value: l.code, label: l.nativeName }))}
              onChange={(value) => choose('language', value)}
              size="sm"
            />
          </div>
        </>
      }
      title={tr('Languages and wording')}
      description={tr('What the screens, the mobile app and the server say, in each language.')}
      list={list}
      create={mayChange && platform === 'mobile' ? { label: msg('Add text'), onClick: () => setAdding(true) } : undefined}
      actions={
        <>
          <Button variant="outline" onClick={() => void download()}>
            <DownloadIcon />
            {tr('Export')}
          </Button>
          {mayChange && (
            <>
              <Button variant="outline" onClick={() => file.current?.click()}>
                <UploadIcon />
                {tr('Import')}
              </Button>
              <input
                ref={file}
                type="file"
                accept="application/json,.json"
                className="sr-only"
                aria-label={tr('File to import')}
                tabIndex={-1}
                onChange={(e) => {
                  const chosen = e.target.files?.[0]
                  e.target.value = ''
                  if (chosen) void upload(chosen)
                }}
              />
            </>
          )}
        </>
      }
    >
      <FormDialog
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        title={tr('Edit text')}
        description={editing?.english}
        schema={z.object({ value: wordingRule })}
        defaultValues={{ value: editing?.value ?? '' }}
        onSubmit={async ({ value }) => {
          await translationsApi.set({ platform, language, key: editing!.key, value })
          toast.success(tr('The wording is saved.'))
          await changed()
        }}
      >
        <TextAreaField name="value" label={tr('Wording')} description={tr('Keep names in braces, such as {example}, exactly as they are.', { example: '{name}' })} rows={4} />
      </FormDialog>
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title={tr('Add text')}
        description={tr('A key the mobile app asks for, and what it says in English.')}
        submitLabel={tr('Add')}
        schema={z.object({ key: z.string().trim().min(1, msg('Enter a key.')).max(600, msg('Use at most 600 characters.')), value: wordingRule })}
        defaultValues={{ key: '', value: '' }}
        onSubmit={async ({ key, value }) => {
          await translationsApi.set({ platform: 'mobile', language: 'en', key, value })
          toast.success(tr('Added {name}.', { name: key }))
          await changed()
        }}
      >
        <TextField name="key" label={tr('Key')} description={tr('Such as checkout.pay_button.')} autoComplete="off" />
        <TextAreaField name="value" label={tr('English')} rows={3} />
      </FormDialog>
    </ListPage>
  )
}
