// Choosing between email and a mobile number. Each choice has its own address.
import { useLocation } from 'react-router-dom'

import { TabLinks } from '@/components/app/tabs'
import { tr } from '@/lib/i18n'

export type Method = 'email' | 'mobile'

export function useMethod(mobileOffered: boolean): Method {
  const { search } = useLocation()
  return mobileOffered && new URLSearchParams(search).get('method') === 'mobile' ? 'mobile' : 'email'
}

export function MethodTabs({ current }: { current: Method }) {
  const { pathname, search } = useLocation()
  const to = (id: string) => {
    const query = new URLSearchParams(search)
    if (id === 'mobile') query.set('method', 'mobile')
    else query.delete('method')
    return query.size ? `${pathname}?${query}` : pathname
  }
  return (
    <div className="-mx-6 -mt-1">
      <TabLinks label={tr('Ways to continue')} tabs={[{ id: 'email', label: tr('Email') }, { id: 'mobile', label: tr('Mobile number') }]} current={current} to={to} />
    </div>
  )
}
