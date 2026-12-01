// Asking the server.
import { request } from '@/api/client'

import * as s from './schema'

export const __name__Api = {
  greeting: () => request('GET', '/__name__', s.greeting),
}
