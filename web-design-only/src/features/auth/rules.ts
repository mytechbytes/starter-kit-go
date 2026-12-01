import { z } from '@/lib/zod'

/** The server decides what a password must be; this only saves a round trip. */
export const newPassword = z.string().min(8, 'Use at least 8 characters.').max(128, 'Use at most 128 characters.')

/** A new password, typed twice. */
export const twice = z
  .object({ password: newPassword, again: z.string() })
  .refine((v) => v.password === v.again, { path: ['again'], message: 'The two passwords are not the same.' })
