// Announcements: notices to everyone, or to those with a role, shown above every page until put away.
import { MegaphoneIcon } from 'lucide-react'
import { lazy } from 'react'

import { defineModule } from '@/core/module'
import { msg } from '@/lib/i18n'

import { Announcements } from './notice'
import { announcementsMay as may } from './permissions'

const AnnouncementsPage = lazy(() => import('./announcements-page'))

export default defineModule({
  name: 'announcements',
  screens: [{ path: '/admin/announcements', element: <AnnouncementsPage />, permission: may.viewAnnouncements }],
  menu: [
    {
      group: 'administration',
      before: '/theme',
      page: { label: msg('Announcements'), to: '/admin/announcements', icon: MegaphoneIcon, permission: may.viewAnnouncements },
    },
  ],
  notices: [{ order: 20, Show: Announcements }],
})
