import { useSearchParams } from 'react-router-dom'

import { PageHeader } from '@/components/app/page'
import { TabLinks } from '@/components/app/tabs'
import { LanguagesSection } from '@/features/translations/languages-section'
import { TextsSection } from '@/features/translations/texts-section'
import { msg, tr } from '@/lib/i18n'

const tabs = [{ id: 'texts', label: msg('Texts') }, { id: 'languages', label: msg('Languages') }]

export default function TranslationsPage() {
  const [address] = useSearchParams()
  const tab = address.get('tab') === 'languages' ? 'languages' : 'texts'
  const links = (
    <TabLinks label={tr('Wording sections')} tabs={tabs} current={tab} to={(id) => (id === 'texts' ? '/admin/translations' : '/admin/translations?tab=languages')} />
  )
  if (tab === 'texts') return <TextsSection above={links} />
  return (
    <>
      {links}
      <PageHeader title={tr('Languages and wording')} description={tr('Which languages people can read the application in.')} />
      <LanguagesSection />
    </>
  )
}
