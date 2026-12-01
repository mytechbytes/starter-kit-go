// The list, dialog, pages and confirmations, on the demo users.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { usersApi } from '@/api'
import { usePreferences } from '@/lib/preferences'

import { answer, choose, click, open, press, type, where } from './render'

const total = 42
const rows = () => screen.getAllByRole('row').slice(1)
const loaded = () => screen.findByRole('link', { name: 'Asha Novak' })
const find = async (search: string) => (await usersApi.list({ page: 1, pageSize: 100, sort: 'name', search, filters: {} })).items

describe('the list', () => {
  it('numbers its rows and continues on the next page', async () => {
    open('/users')
    await loaded()
    expect(rows()).toHaveLength(10)
    screen.getByText(`1–10 of ${total} results`)
    press('Next')
    await screen.findByText(`11–20 of ${total} results`)
    await waitFor(() => expect(within(rows()[0]).getAllByRole('cell')[1].textContent).toBe('11'))
    expect(where()).toBe('/users?page=2')
  })

  it('searches and orders, keeping both in the address', async () => {
    open('/users')
    await loaded()
    type('Search this list', 'kavya')
    await screen.findByText('1–3 of 3 results')
    click(within(screen.getByRole('columnheader', { name: /User/ })).getByRole('button'))
    await waitFor(() => expect(where()).toBe('/users?q=kavya&sort=-name'))
    await waitFor(() => expect(rows()[0].textContent).toContain('Kavya Silva'))
  })

  it('filters from the panel and can be cleared', async () => {
    open('/users')
    await loaded()
    press('Filters')
    await screen.findByRole('dialog')
    await choose('Status', 'Invited')
    await screen.findByText('1–4 of 4 results')
    expect(where()).toBe('/users?status=invited')
    press('Clear filters')
    await screen.findByText(`1–10 of ${total} results`)
  })

  it('offers to clear a search that finds nothing', async () => {
    open('/users?q=nobody')
    await screen.findByText('Nothing matches')
    press('Clear search and filters')
    await loaded()
  })

  it('remembers hidden columns in the browser', async () => {
    open('/users')
    await loaded()
    press('Columns')
    click(await screen.findByRole('menuitemcheckbox', { name: 'Joined' }))
    await waitFor(() => expect(screen.queryByRole('columnheader', { name: /Joined/, hidden: true })).toBeNull())
    expect(JSON.parse(localStorage.getItem('dashboard.preferences')!)['table.users'].hidden).toEqual(['createdAt'])
  })

  it('shows the same rows as a grid, and takes the page size chosen', async () => {
    open('/users')
    await loaded()
    press('Grid view')
    expect(screen.queryByRole('table')).toBeNull()
    screen.getByRole('checkbox', { name: 'Select Asha Novak' })
    await choose('Page size', '50')
    await screen.findByText(`1–${total} of ${total} results`)
  })

  it('works with preferences saved elsewhere, and says if saving fails', async () => {
    const save = vi.fn().mockRejectedValue(new Error('offline'))
    await usePreferences.getState().use({ load: () => ({ 'table.users': { pageSize: 25 } }), save })
    open('/users')
    await screen.findByText(`1–25 of ${total} results`)
    press('Grid view')
    await screen.findAllByText('Your screen settings could not be saved.')
    expect(save).toHaveBeenCalledWith('table.users', { hidden: [], pageSize: 25, view: 'grid' })
  })

  it('changes the ticked rows together', async () => {
    open('/users')
    await loaded()
    click(screen.getByRole('checkbox', { name: 'Select all on this page' }))
    const bar = within(screen.getByRole('region', { name: 'Selected rows' }))
    click(bar.getByRole('button', { name: /^Deactivate/ }))
    await answer('Deactivate')
    await screen.findByText(/^Deactivated \d+ users\.$/)
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Selected rows' })).toBeNull())
  })

  it('deletes only after asking', async () => {
    open('/users')
    await loaded()
    press('Actions for Asha Novak')
    click(await screen.findByRole('menuitem', { name: 'Delete' }))
    await screen.findByText('Delete Asha Novak?')
    await answer('Cancel')
    expect(await find('asha novak')).toHaveLength(1)

    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    press('Actions for Asha Novak')
    click(await screen.findByRole('menuitem', { name: 'Delete' }))
    await answer('Delete')
    await screen.findByText(`1–10 of ${total - 1} results`)
    expect(await find('asha novak')).toHaveLength(0)
  })
})

describe('forms', () => {
  it('checks a new user, and shows the server’s refusal at its input', async () => {
    open('/users')
    await loaded()
    press('Add user')
    await screen.findByRole('dialog')
    press('Add')
    await screen.findByText('Enter a name.')
    screen.getByText('Enter a valid email address.')

    type('Name', 'New Person')
    type('Email', 'ASHA.NOVAK@example.com')
    press('Add')
    await screen.findByText('Another account uses this address.')
    expect(screen.getByLabelText('Email').getAttribute('aria-invalid')).toBe('true')

    type('Email', 'new.person@example.com')
    press('Add')
    await screen.findByText('Invited New Person.')
    await screen.findByText(`1–10 of ${total + 1} results`)
  })

  it('creates on a page of its own, then opens the user', async () => {
    open('/users/new')
    await screen.findByRole('heading', { name: 'Add user' })
    type('Name', 'Page Person')
    type('Email', 'page.person@example.com')
    await choose('Role', 'Manager')
    press('Add user')
    await screen.findByRole('heading', { name: 'Page Person' })
    expect((await find('page person'))[0]).toMatchObject({ roleName: 'Manager', status: 'invited' })
  })

  it('edits a user, saving only when something changed', async () => {
    open('/users/u4')
    await screen.findByRole('heading', { name: 'Asha Okafor' })
    const save = () => screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement
    expect(save().disabled).toBe(true)
    type('Display name', 'Asha O.')
    await waitFor(() => expect(save().disabled).toBe(false))
    press('Save changes')
    await screen.findByRole('heading', { name: 'Asha O.' })
  })

  it('leaves the page of a user it deletes', async () => {
    open('/users/u5')
    await screen.findByRole('heading', { name: 'Ben Okafor' })
    press('Delete')
    await answer('Delete')
    await waitFor(() => expect(where()).toBe('/users'))
  })

  it('says when a user does not exist', async () => {
    open('/users/zzz')
    await screen.findByText('No such user.')
  })
})
