// What is said while changes are refused, above every page and on the sign-in screens.
import { useQuery } from '@tanstack/react-query'
import { WrenchIcon } from 'lucide-react'
import { useContext } from 'react'

import { SessionContext } from '@/auth/session'
import { Band, inReaders } from '@/components/app/banners'
import { when } from '@/lib/format'
import { tr } from '@/lib/i18n'

import { maintenanceApi } from './api'
import { maintenanceMay } from './permissions'

export const maintenanceKey = ['maintenance']

/** The notice while changes are refused. It shows on the sign-in screens too. */
export function MaintenanceNotice() {
  const { data } = useQuery({ queryKey: maintenanceKey, queryFn: maintenanceApi.state, refetchInterval: 60_000 })
  // The sign-in screens show it too, where there is nobody to ask about.
  const session = useContext(SessionContext)
  if (!data?.enabled) return null
  return (
    <div role="status">
      <Band tone="warning" icon={<WrenchIcon />}>
        <p className="font-medium whitespace-pre-line">
          {inReaders(data.messages) ?? tr('The application is being maintained. You can look, but nothing can be changed for now.')}
        </p>
        {data.expectedEnd && <p className="text-muted-foreground">{tr('Expected to be over by {time}.', { time: when(data.expectedEnd) })}</p>}
        {session?.permissions.includes(maintenanceMay.workDuringMaintenance) && !session.support && <p className="text-muted-foreground">{tr('You can still make changes.')}</p>}
      </Band>
    </div>
  )
}
