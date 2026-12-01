// Asking for what matches.
import { request } from '@/api/client'

import * as s from './schema'

export const searchApi = {
  find: (q: string) => request('GET', '/search', s.searchResults, { query: { q } }),
}
