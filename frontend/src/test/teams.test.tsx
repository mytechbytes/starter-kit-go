// Teams: choosing one, looking after its members and roles, and answering an invitation. In data.json the
// administrator (u1) owns Design, the manager (u2) is its Team Admin and owns Support, and the viewer (u3) is a Member.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { authApi, teamsApi } from '@/api'

import { actAs, actingAs, invitationLink, joining } from './fake-api/server'
import { answer, choose, click, open, press, type, where } from './render'

const heading = (name: string) => screen.findByRole('heading', { name })
const region = (name: string) => screen.findByRole('region', { name })
// Notices are dialogs too, so one is asked for by its name.
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
const all = { page: 1, pageSize: 100, sort: 'name', search: '', filters: {} }

/** A row of a list, by a word in it. */
const row = async (text: string) => (await screen.findByText(text)).closest('tr')!

async function act(name: string, action: string) {
  click(await screen.findByRole('button', { name: `Actions for ${name}` }))
  click(await screen.findByRole('menuitem', { name: action }))
}

describe('the current team', () => {
  it('is named at the head of the menu, and can be changed there', async () => {
    open('/teams/t1/members', 'manager')
    click(await screen.findByRole('button', { name: /^Current team: Design,.*Switch team$/ }))
    click(await screen.findByRole('menuitem', { name: /Support/ }))
    await screen.findByText('You are now in Support.')
    await screen.findByRole('button', { name: /^Current team: Support,.*Switch team$/ })
    // The same page of the team chosen.
    await waitFor(() => expect(where()).toBe('/teams/t2/members'))
    await screen.findByText('Who is in Support.')
    actAs('u2')
    expect((await authApi.me()).activeTeamId).toBe('t2')
  })
})

describe('your teams', () => {
  it('lists them, and makes a new one that becomes the current one', async () => {
    open('/settings/teams', 'manager')
    const design = await screen.findByRole('group', { name: 'Design' })
    within(design).getByText('Current')
    within(design).getByText(/3 members · Team Admin/)
    expect(within(design).queryByRole('button', { name: 'Switch to Design' })).toBeNull()
    click(within(screen.getByRole('group', { name: 'Support' })).getByRole('button', { name: 'Switch to Support' }))
    await screen.findByText('You are now in Support.')

    press('Create team')
    await dialog('Create a team')
    press('Create')
    await screen.findByText('Enter a team name.')
    type('Name', 'Research')
    press('Create')
    // The list names it too, so wait for its own page.
    await waitFor(() => expect(where()).toMatch(/^\/teams\/t-/))
    await screen.findByRole('heading', { level: 1, name: 'Research' })
    await screen.findByRole('button', { name: /^Current team: Research,.*Switch team$/ })
  })

  it('shows the members of the current team in the settings, with a way to invite', async () => {
    open('/settings/members')
    const panel = await region('Team members')
    await within(panel).findByRole('group', { name: 'Leo Martins' })
    within(panel).getByRole('group', { name: 'nina@example.com' })
    click(within(panel).getByRole('button', { name: 'Invite member' }))
    await dialog('Invite member')
    type('Email', 'asha@example.com')
    press('Send invitation')
    await screen.findByText('Invitation sent to asha@example.com.')
    await within(panel).findByRole('group', { name: 'asha@example.com' })
  })

  it('offers a member nothing they may not do', async () => {
    open('/settings/members', 'viewer')
    const panel = await region('Team members')
    await within(panel).findByRole('group', { name: 'Leo Martins' })
    expect(within(panel).queryByRole('button', { name: 'Invite member' })).toBeNull()
  })
})

describe('a team’s page', () => {
  it('saves its name and settings', async () => {
    open('/teams/t1')
    await heading('Design')
    await screen.findByLabelText('Team name')
    type('Team name', 'Design studio')
    type('Days to answer an invitation', '45')
    press('Save changes')
    await screen.findByText('Choose from 1 to 30 days.')
    type('Days to answer an invitation', '3')
    press('Save changes')
    await screen.findByText('The team is saved.')
    await heading('Design studio')
    await screen.findByRole('button', { name: /^Current team: Design studio,.*Switch team$/ })
  })

  it('can be looked at, not changed, by a member, who can leave it', async () => {
    open('/teams/t1', 'viewer')
    await heading('Design')
    screen.getByText('Your role in this team does not include changing it.')
    expect(screen.queryByLabelText('Team name')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Delete team' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Transfer ownership' })).toBeNull()
    click(await screen.findByRole('button', { name: 'Leave team' }))
    await answer('Leave')
    await screen.findByText('You left Design.')
    await waitFor(() => expect(where()).toBe('/settings/teams'))
    await screen.findByText('You are not in a team yet.')
  })

  it('is not there for someone outside it', async () => {
    open('/teams/t2', 'viewer')
    await screen.findByText('There is nothing at this address.')
  })

  it('is archived and restored', async () => {
    open('/teams/t1')
    click(await screen.findByRole('button', { name: 'Archive' }))
    await answer('Archive')
    await screen.findByText('Nothing in an archived team can be changed.')
    expect(screen.queryByRole('link', { name: 'Invitations' })).not.toBeNull()
    click(await screen.findByRole('button', { name: 'Restore' }))
    await screen.findByText('Restored Design.')
    await screen.findByLabelText('Team name')
  })

  it('is handed to another member, after proof', async () => {
    open('/teams/t1')
    click(await screen.findByRole('button', { name: 'Transfer ownership' }))
    await dialog('Transfer ownership')
    await choose('New owner', 'Priya Menon (manager@example.com)')
    type('Current password', 'wrong')
    press('Transfer')
    await screen.findByText('This is not your current password.')
    type('Current password', 'Demo@12345')
    press('Transfer')
    await screen.findByText('The team has a new owner.')
    await screen.findByRole('button', { name: 'Leave team' })
    actAs('u2')
    expect((await teamsApi.get('t1')).isOwner).toBe(true)
  })

  it('is deleted, after proof', async () => {
    open('/teams/t1')
    click(await screen.findByRole('button', { name: 'Delete team' }))
    await dialog('Delete Design for good?')
    type('Current password', 'Demo@12345')
    press('Delete for good')
    await screen.findByText('Deleted Design.')
    await waitFor(() => expect(where()).toBe('/settings/teams'))
    await expect(teamsApi.get('t1')).rejects.toMatchObject({ status: 404 })
  })

  it('takes a logo', async () => {
    open('/teams/t1')
    const file = new File(['x'], 'logo.png', { type: 'image/png' })
    const input = await screen.findByLabelText('Logo file')
    Object.defineProperty(input, 'files', { value: [file] })
    const { fireEvent } = await import('@testing-library/react')
    fireEvent.change(input)
    await screen.findByText('The logo is changed.')
    click(await screen.findByRole('button', { name: 'Remove logo' }))
    await screen.findByText('The logo is removed.')
  })
})

describe('members', () => {
  it('are invited, and the invitation is sent again or cancelled', async () => {
    open('/teams/t1/members')
    await screen.findByText('nina@example.com')
    press('Invite member')
    await dialog('Invite member')
    type('Email', 'viewer@example.com')
    press('Send invitation')
    await screen.findByText('This person is already in the team.')
    type('Email', 'asha@example.com')
    await choose('Role', 'Team Admin')
    press('Send invitation')
    await screen.findByText('Invitation sent to asha@example.com.')
    within(await row('asha@example.com')).getByText('Team Admin')
    within(await row('asha@example.com')).getByText('Invited')
    const first = invitationLink('asha@example.com')
    expect(first).not.toBeNull()
    await act('asha@example.com', 'Send again')
    await screen.findByText('Invitation sent to asha@example.com.', {}, { timeout: 2000 })
    await waitFor(() => expect(invitationLink('asha@example.com')).not.toBe(first))
    await act('asha@example.com', 'Cancel invitation')
    await answer('Cancel invitation')
    await waitFor(() => expect(screen.queryByText('asha@example.com')).toBeNull())
  })

  it('are added directly only if already known', async () => {
    open('/teams/t1/members')
    click(await screen.findByRole('button', { name: 'Add member' }))
    await dialog('Add member')
    type('Email', 'nobody@example.com')
    press('Add')
    await screen.findByText(/Only people you already share a team with can be added directly/)
  })

  it('have their role changed, are suspended, reactivated and removed', async () => {
    open('/teams/t1/members')
    await act('Leo Martins', 'Change role')
    await dialog('Change the role of Leo Martins')
    await choose('Role', 'Team Admin')
    press('Save')
    await screen.findByText('The role is changed.')
    await waitFor(async () => within(await row('Leo Martins')).getByText('Team Admin'))
    await act('Leo Martins', 'Suspend')
    await answer('Suspend')
    await waitFor(async () => within(await row('Leo Martins')).getByText('Suspended'))
    await act('Leo Martins', 'Reactivate')
    await waitFor(async () => within(await row('Leo Martins')).getByText('Active'))
    await act('Leo Martins', 'Remove')
    await answer('Remove')
    await waitFor(() => expect(screen.queryByText('Leo Martins')).toBeNull())
  })

  it('offers only viewing where someone may not be changed', async () => {
    open('/teams/t1/members', 'manager')
    click(await screen.findByRole('button', { name: 'Actions for Sam Taylor' }))
    await screen.findByRole('menuitem', { name: 'View' })
    expect(screen.queryByRole('menuitem', { name: 'Remove' })).toBeNull()
  })

  it('has a page each, from which they can be removed', async () => {
    open('/teams/t1/members/m3')
    await heading('Leo Martins')
    await screen.findByText('What Member may do')
    press('Remove')
    await answer('Remove')
    await waitFor(() => expect(where()).toBe('/teams/t1/members'))
    actAs('u1')
    await expect(teamsApi.members('t1', all)).resolves.toMatchObject({ total: 3 })
  })

  it('has a history of invitations', async () => {
    open('/teams/t1/invitations')
    await act('nina@example.com', 'Cancel invitation')
    await answer('Cancel invitation')
    await waitFor(async () => within(await row('nina@example.com')).getByText('Cancelled'))
  })
})

describe('team roles', () => {
  it('are added, given permissions, and deleted', async () => {
    open('/teams/t1/roles')
    await screen.findByRole('group', { name: 'Member' })
    expect(screen.queryByRole('button', { name: 'Rename Member' })).toBeNull()
    press('Add role')
    await dialog('Add role')
    type('Name', 'member')
    press('Add')
    await screen.findByText('This team already has a role of this name.')
    type('Name', 'Reviewer')
    press('Add')
    await screen.findByText('Added Reviewer.')
    await screen.findByRole('group', { name: 'Reviewer' })

    const box = (name: string) => screen.getByRole('checkbox', { name })
    expect(box('Reviewer: View the team').getAttribute('aria-disabled')).toBe('true')
    expect(box('Reviewer: Transfer ownership').getAttribute('aria-disabled')).toBe('true')
    expect(box('Member: Invite members').getAttribute('aria-disabled')).toBe('true')
    click(box('Reviewer: Invite members'))
    await region('Unsaved changes')
    press('Save changes')
    await screen.findByText('Saved 1 role.')
    // What the choice is no use without came with it.
    await waitFor(() => expect(box('Reviewer: View members and invitations').getAttribute('aria-checked')).toBe('true'))

    press('Delete Reviewer')
    await answer('Delete')
    await screen.findByText('Deleted Reviewer.')
    await waitFor(() => expect(screen.queryByRole('group', { name: 'Reviewer' })).toBeNull())
  })

  it('are only looked at by a member', async () => {
    open('/teams/t1/roles', 'viewer')
    await screen.findByRole('group', { name: 'Member' })
    expect(screen.queryByRole('button', { name: 'Add role' })).toBeNull()
  })
})

describe('an invitation to a team', () => {
  const link = '/team-invitation#token=seeded-invitation'

  it('creates an account for someone new, who arrives in the team', async () => {
    open(link, null)
    await heading('Join Design')
    screen.getByText('Sam Taylor invited nina@example.com')
    type('First name', 'Nina')
    type('Password', 'a good password')
    type('Password again', 'a good password')
    press('Create account and join')
    await screen.findByText('Accept the terms and the privacy policy to continue.')
    click(screen.getByRole('checkbox'))
    press('Create account and join')
    await heading('Design')
    await screen.findByText('You joined Design.')
    expect(where()).toBe('/teams/t1')
    expect((await authApi.me()).user).toMatchObject({ email: 'nina@example.com' })
  })

  it('says when registration is closed', async () => {
    actAs('u1')
    const { settingsApi } = await import('@/api')
    await settingsApi.save({ ...(await settingsApi.get()), allowRegistration: false })
    open(link, null)
    await screen.findByText(/Registration is closed/)
  })

  /** An invitation from the manager to the administrator, who has an account, to join Support. */
  async function forSomeoneKnown() {
    actAs('u2')
    await teamsApi.invite('t2', { email: 'admin@example.com', roleId: 'team-member', expiresInDays: 7 })
    return invitationLink('admin@example.com')!
  }

  it('is accepted by signing in', async () => {
    open(await forSomeoneKnown(), null)
    await heading('Join Support')
    type('Password', 'wrong password')
    press('Sign in and accept')
    await screen.findByText('Email or password is wrong.')
    type('Password', 'Demo@12345')
    press('Sign in and accept')
    await heading('Support')
    expect(actingAs()).toBe('u1')
    await screen.findByRole('button', { name: /^Current team: Support,.*Switch team$/ })
  })

  it('asks for the second step where the account has one', async () => {
    joining.security.u1 = { twoStep: true }
    open(await forSomeoneKnown(), null)
    await heading('Join Support')
    type('Password', 'Demo@12345')
    press('Sign in and accept')
    await screen.findByLabelText('Code')
    type('Code', joining.code)
    press('Verify and accept')
    await heading('Support')
  })

  it('is accepted by the person signed in, and nobody else', async () => {
    const mine = await forSomeoneKnown()
    open(mine, 'viewer')
    await screen.findByText('This invitation is for another address. Sign out to answer it.')
    expect(screen.queryByRole('button', { name: 'Accept invitation' })).toBeNull()
    press('Sign out and continue')
    await screen.findByRole('button', { name: 'Sign in and accept' })
    type('Password', 'Demo@12345')
    press('Sign in and accept')
    await heading('Support')
  })

  it('is accepted with one press when already signed in', async () => {
    open(await forSomeoneKnown(), 'admin')
    click(await screen.findByRole('button', { name: 'Accept invitation' }))
    await heading('Support')
  })

  it('can be declined, and its link then no longer works', async () => {
    const view = open(link, null)
    click(await screen.findByRole('button', { name: 'Decline invitation' }))
    await answer('Decline')
    await screen.findByText('You declined the invitation. Nothing else changed.')
    view.unmount()
    open(link, null)
    await screen.findByText(/This invitation has expired, was withdrawn or was already used/)
  })
})
