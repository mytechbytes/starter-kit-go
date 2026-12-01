// The wording of every message the application sends.
import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router-dom'

import { templatesApi, translationsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SelectOne } from '@/components/app/select-one'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useLanguageOptions } from '@/features/language/model'
import { categoryNames, channelNames, noticeKey } from '@/features/notifications/model'
import { rowButton } from '@/features/settings/edit-value'
import { translationsKey } from '@/features/translations/model'
import { messageOf } from '@/lib/format'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

export const templatesKey = (language: string) => [noticeKey, 'templates', language]

export const useTemplates = (language: string) => useQuery({ queryKey: templatesKey(language), queryFn: () => templatesApi.all(language) })

/** The language whose wording is being looked at, kept in the address: English unless it says. */
export function useTemplateLanguage() {
  const [address, setAddress] = useSearchParams()
  const language = address.get('language') || 'en'
  return {
    language,
    /** To put after an address that stays in this language. */
    query: language === 'en' ? '' : `?language=${encodeURIComponent(language)}`,
    choose: (next: string) => setAddress(next === 'en' ? {} : { language: next }, { replace: true }),
  }
}

/** Those who manage languages may word messages in one before it is offered; others see the offered ones. */
function useWordingLanguages(kept: string) {
  const mayList = useCan()(may.viewTranslations)
  const offered = useLanguageOptions(kept)
  const all = useQuery({
    queryKey: [...translationsKey, 'languages'],
    queryFn: async () => (await translationsApi.languages()).items,
    enabled: mayList,
  })
  return mayList && all.data ? all.data.map((l) => ({ value: l.code, label: l.nativeName })) : offered
}

export function TemplateLanguage() {
  const { language, choose } = useTemplateLanguage()
  const options = useWordingLanguages(language)
  return <SelectOne label={tr('Language of the messages')} size="sm" value={language} options={options} onChange={choose} />
}

export default function TemplatesPage() {
  const { language, query } = useTemplateLanguage()
  const { data, error, refetch } = useTemplates(language)
  const categories = [...new Set(data?.map((t) => t.category))]
  return (
    <>
      <PageHeader
        title={tr('Message templates')}
        description={tr('The wording of every notification, email and text message.')}
        actions={<TemplateLanguage />}
      />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-96" />
      ) : (
        categories.map((category) => (
          <Card key={category}>
            <CardContent>
              <SettingsPanel title={tr(categoryNames()[category] ?? category)}>
                {data.filter((t) => t.category === category).map((t) => (
                  <SettingRow
                    key={`${t.event} ${t.channel}`}
                    title={`${tr(t.name)} · ${tr(channelNames[t.channel])}`}
                    description={t.subject || t.body}
                    tag={t.changed ? <Status tone="info">{tr('Changed')}</Status> : undefined}
                  >
                    <Link
                      to={`/admin/templates/${t.event}/${t.channel}${query}`}
                      className={cn(buttonVariants({ variant: 'outline' }), rowButton)}
                      aria-label={tr('Open {name}, {value}', { name: tr(t.name), value: tr(channelNames[t.channel]) })}
                    >{tr('Open')}</Link>
                  </SettingRow>
                ))}
              </SettingsPanel>
            </CardContent>
          </Card>
        ))
      )}
    </>
  )
}
