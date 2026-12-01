// Maintenance mode: a switch that stops changes while the application is worked on, and the notice people are shown.
import { WrenchIcon } from 'lucide-react'
import { lazy } from 'react'

import { defineModule } from '@/core/module'
import { msg } from '@/lib/i18n'

import { MaintenanceNotice } from './notice'
import { maintenanceMay } from './permissions'

const MaintenancePage = lazy(() => import('./maintenance-page'))

export default defineModule({
  name: 'maintenance',
  screens: [{ path: '/admin/maintenance', element: <MaintenancePage />, permission: maintenanceMay.switchMaintenance }],
  menu: [
    {
      group: 'administration',
      before: '/theme',
      page: { label: msg('Maintenance'), to: '/admin/maintenance', icon: WrenchIcon, permission: maintenanceMay.switchMaintenance },
    },
  ],
  notices: [{ order: 10, Show: MaintenanceNotice, signIn: true }],
})
