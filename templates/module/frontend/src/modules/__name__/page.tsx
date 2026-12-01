// The module's first screen.
import { useQuery } from '@tanstack/react-query'

import { PageHeader, Problem } from '@/components/app/page'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'

import { __name__Api } from './api'

export default function __Name__Page() {
  const { data, error, refetch } = useQuery({ queryKey: ['__name__'], queryFn: __name__Api.greeting })
  return (
    <div className="space-y-6">
      <PageHeader title={tr('__Name__')} description={data && tr('The server has the {module} module.', { module: data.module })} />
      {error && <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>}
    </div>
  )
}
