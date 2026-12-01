// Zod, set up before any schema is made. Import it from here: a schema made earlier would try to build code from text,
// which a strict Content-Security-Policy refuses.
import { z } from 'zod'

z.config({ jitless: true })

export { z }
