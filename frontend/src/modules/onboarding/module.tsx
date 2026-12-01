// The getting-started checklists: a person's on the dashboard and profile, and a team's on its page.
import { defineModule } from '@/core/module'

import { MyChecklist, TeamChecklist } from './checklist'

export default defineModule({
  name: 'onboarding',
  panels: [
    { place: 'dashboard', Show: MyChecklist },
    { place: 'profile', Show: MyChecklist },
    { place: 'team', Show: TeamChecklist },
  ],
})
