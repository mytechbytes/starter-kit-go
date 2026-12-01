// Reading the application in another language, and administrators changing its wording.
import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { wordings } from './fake-api/server'
import { readTexts } from '@/features/translations/texts-section'

import { answer, click, open, press, type, where } from './render'

const switchTo = async (current: string, language: string) => {
  click(await screen.findByRole('button', { name: new RegExp(`^(Language|भाषा): ${current}$`) }))
  click(await screen.findByRole('menuitemradio', { name: language }))
}
const saved = () => JSON.parse(localStorage.getItem('dashboard.preferences') ?? '{}') as { language?: string }

describe('the language', () => {
  it('is chosen before signing in, and remembered by the browser', async () => {
    open('/sign-in', null)
    await screen.findByRole('heading', { name: 'Sign in' })
    await switchTo('English', 'हिन्दी')
    await screen.findByRole('heading', { name: 'साइन इन करें' })
    expect(saved().language).toBe('hi')
    expect(document.documentElement.lang).toBe('hi')
    cleanup()
    open('/register', null)
    await screen.findByRole('heading', { name: 'खाता बनाएँ' })
    await switchTo('हिन्दी', 'English')
    await screen.findByRole('heading', { name: 'Create an account' })
  })

  it('belongs to the account of whoever is signed in', async () => {
    open('/profile')
    await screen.findByRole('heading', { name: 'Sam Taylor' })
    await switchTo('English', 'हिन्दी')
    await screen.findByRole('button', { name: /^Sam Taylor का खाता,/ })
    cleanup()
    // Another browser, with nothing remembered.
    localStorage.clear()
    open('/profile')
    await screen.findByRole('button', { name: /^Sam Taylor का खाता,/ })
    within(screen.getByRole('navigation', { name: 'मुख्य' })).getByRole('link', { name: 'डैशबोर्ड' })
  })

  it('offers no choice where there is one language', async () => {
    wordings.languages[1].enabled = false
    open('/sign-in', null)
    await screen.findByRole('heading', { name: 'Sign in' })
    await waitFor(() => expect(screen.queryByRole('button', { name: /^Language:/ })).toBeNull())
  })

  it('shows wording an administrator changed, English included', async () => {
    wordings.changed['web en'] = { 'Welcome back.': 'Good to see you again.' }
    open('/sign-in', null)
    await screen.findByText('Good to see you again.')
  })
})

const row = async (text: string) => (await screen.findAllByText(text, { selector: 'td span' }))[0].closest('tr')!
const act = async (text: string, action: string) => {
  click(within(await row(text)).getByRole('button', { name: `Actions for ${text}` }))
  click(await screen.findByRole('menuitem', { name: action }))
}
const searchFor = (words: string) => fireEvent.change(screen.getByRole('searchbox', { name: 'Search this list' }), { target: { value: words } })
const write = (value: string) => fireEvent.change(screen.getByLabelText('Wording', { selector: 'textarea' }), { target: { value } })

describe('languages and wording', () => {
  it('are changed by an administrator, and the screens follow at once', async () => {
    open('/admin/translations?language=en')
    await screen.findByRole('heading', { name: 'Languages and wording' })
    searchFor('Search this list')
    await act('Search this list', 'Edit')
    write('Find in this list')
    press('Save')
    await screen.findByText('The wording is saved.')
    // The very screen being used is worded anew, and the confirmation stays through it.
    await screen.findByRole('searchbox', { name: 'Find in this list' })
    screen.getByText('The wording is saved.')
    expect(wordings.changed['web en']).toEqual({ 'Search this list': 'Find in this list' })
  })

  it('keeps what is filled into a text, and can go back to the built-in wording', async () => {
    open('/admin/translations?language=hi&q=Added+%7Bname%7D.')
    await act('Added {name}.', 'Edit')
    write('जोड़ा')
    press('Save')
    await screen.findByText('Keep exactly these, as they are filled in: {name}')
    write('{name} जुड़े।')
    press('Save')
    await screen.findByText('The wording is saved.')
    expect(within(await row('Added {name}.')).getByText('Changed')).toBeTruthy()
    await act('Added {name}.', 'Undo the change')
    await answer('Use built-in')
    await screen.findByText('The built-in wording is in use.')
    await waitFor(async () => expect(within(await row('Added {name}.')).getByText('Built-in')).toBeTruthy())
  })

  it('takes the texts of a mobile app, one at a time or many', async () => {
    open('/admin/translations?platform=mobile&language=en')
    click(await screen.findByRole('button', { name: 'Add text' }))
    type('Key', 'checkout.pay')
    fireEvent.change(screen.getByLabelText('English', { selector: 'textarea' }), { target: { value: 'Pay now' } })
    press('Add')
    await row('Pay now')
    const file = new File([JSON.stringify({ messages: { 'checkout.total': 'Total', 'checkout.back': 'Back' } })], 'mobile.en.json', { type: 'application/json' })
    fireEvent.change(screen.getByLabelText('File to import'), { target: { files: [file] } })
    await answer('Import')
    await screen.findByText('Imported 2 texts.')
    await row('Total')
    await act('Pay now', 'Remove translation')
    await answer('Remove')
    await waitFor(() => expect(wordings.changed['mobile en']).toEqual({ 'checkout.total': 'Total', 'checkout.back': 'Back' }))
  })

  it('saves the wording of a language as a file', async () => {
    const created = vi.fn((_: Blob) => 'blob:wording')
    URL.createObjectURL = created
    URL.revokeObjectURL = () => {}
    const saved = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.download).toBe('web.hi.json')
    })
    open('/admin/translations?language=hi')
    click(await screen.findByRole('button', { name: 'Export' }))
    await waitFor(() => expect(saved).toHaveBeenCalled())
    const content = await created.mock.calls[0][0].text()
    expect(readTexts(content)?.['Sign in']).toBe('साइन इन करें')
    vi.restoreAllMocks()
  })

  it('reads only a file of texts', () => {
    expect(readTexts('{"a": "b"}')).toEqual({ a: 'b' })
    for (const wrong of ['', 'not json', '[]', '{}', '{"a": 1}', '{"messages": []}']) expect(readTexts(wrong)).toBeNull()
  })

  it('adds a language and offers it', async () => {
    open('/admin/translations?tab=languages')
    click(await screen.findByRole('button', { name: 'Add language' }))
    type('Code', 'TA')
    type('Name in English', 'Tamil')
    type('Name in its own writing', 'தமிழ்')
    press('Add')
    await screen.findByText('Enter a language code such as ta or pt-BR.')
    type('Code', 'ta')
    press('Add')
    const added = await screen.findByRole('group', { name: 'தமிழ் (ta)' })
    expect((screen.getByRole('switch', { name: 'Offer English' }) as HTMLElement).getAttribute('aria-disabled')).toBe('true')
    click(within(added).getByRole('switch', { name: 'Offer Tamil' }))
    await waitFor(() => expect(wordings.languages.find((l) => l.code === 'ta')?.enabled).toBe(true))
    click(await screen.findByRole('button', { name: /^Language:/ }))
    await screen.findByRole('menuitemradio', { name: 'தமிழ்' })
  })

  it('is closed to those without the permission', async () => {
    open('/admin/translations', 'viewer')
    await screen.findByText('You cannot open this page')
    expect(where()).toBe('/admin/translations')
  })
})
