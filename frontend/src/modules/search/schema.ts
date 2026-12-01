// What a search finds.
import { z } from '@/lib/zod'

/**
 * What a search finds: only what the one asking could open. Other kinds of record the server has come beside these, and
 * are read by whoever shows them.
 */
export const searchResults = z.looseObject({
  people: z.array(z.object({
    id: z.string(), name: z.string(), email: z.string(), phone: z.string(),
    /** Set where the person is opened as a member of a team. */
    teamId: z.string().nullable(), memberId: z.string().nullable(), teamName: z.string(),
  })),
  teams: z.array(z.object({
    id: z.string(), name: z.string(), ownerName: z.string(), personal: z.boolean(), archived: z.boolean(),
    /** Opened in administration, not as one of one's own teams. */
    administration: z.boolean(),
  })),
})
export type SearchResults = z.infer<typeof searchResults>
