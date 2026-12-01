// The getting-started checklists.
import { z } from '@/lib/zod'

export const onboardingStep = z.enum(['profile', 'protect', 'team', 'describe', 'logo', 'invite'])
export type OnboardingStep = z.infer<typeof onboardingStep>
/** What is left to do after joining, for a person or a team. */
export const checklist = z.object({ steps: z.array(z.object({ key: onboardingStep, done: z.boolean() })), dismissed: z.boolean() })
export type Checklist = z.infer<typeof checklist>
