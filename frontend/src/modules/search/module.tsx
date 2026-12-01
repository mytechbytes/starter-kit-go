// Search: finding a page or a record from anywhere.
import { defineModule } from '@/core/module'

import { GlobalSearch } from './global-search'

export default defineModule({
  name: 'search',
  TopBar: GlobalSearch,
})
