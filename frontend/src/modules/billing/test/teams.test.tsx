// What billing adds to the pages administrators see of teams.
import { screen, within } from '@testing-library/react'
import { describe, it } from 'vitest'

import { click, open } from '@/test/render'

describe('a team’s plan, seen by administrators', () => {
  it('is a column of the list, and said on the team’s page', async () => {
    open('/admin/teams')
    const design = (await screen.findByRole('link', { name: 'Design' })).closest('tr')!
    await within(design).findByText('Team')
    click(screen.getByRole('link', { name: 'Design' }))
    await screen.findByText(/Owned by Sam Taylor · 3 members · Team plan/)
  })
})
