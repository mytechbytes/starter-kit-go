// __Name__: say here what the module is.
import { BoxIcon } from 'lucide-react'
import { lazy } from 'react'

import { defineModule } from '@/core/module'
import { msg } from '@/lib/i18n'

const __Name__Page = lazy(() => import('./page'))

export default defineModule({
  name: '__name__',
  screens: [{ path: '/__name__', element: <__Name__Page /> }],
  menu: [
    {
      group: 'administration',
      before: '/theme',
      page: { label: msg('__Name__'), to: '/__name__', icon: BoxIcon },
    },
  ],
})
