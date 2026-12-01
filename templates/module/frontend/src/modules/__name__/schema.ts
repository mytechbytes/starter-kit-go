// What the server answers.
import { z } from '@/lib/zod'

export const greeting = z.object({ module: z.string() })
