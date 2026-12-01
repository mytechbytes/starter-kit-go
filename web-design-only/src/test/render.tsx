import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'

import App from '@/App'
import { token } from '@/api/client'

let address = ''
function Address() {
  const location = useLocation()
  address = location.pathname + location.search
  return null
}
/** Where the application is now. */
export const where = () => address

/** The demo accounts of data.json. */
export const accounts = { admin: 'u1', manager: 'u2', viewer: 'u3' }

/** Opens the whole application at an address, signed in as one of the demo accounts, or as nobody. */
export function open(path: string, as: keyof typeof accounts | null = 'admin') {
  token.set(as ? `demo.${accounts[as]}` : undefined)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <App />
        <Address />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

export const click = (element: HTMLElement) => fireEvent.click(element)
export const press = (name: string | RegExp) => click(screen.getByRole('button', { name }))
export const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label, { selector: 'input' }), { target: { value } })

/** Picks from a drop-down. */
export async function choose(label: string, option: string) {
  click(screen.getByRole('combobox', { name: label }))
  const found = await screen.findByRole('option', { name: option })
  fireEvent.pointerDown(found)
  fireEvent.click(found)
}

/** Presses a button in the dialog, once there is one. */
export async function answer(name: string, role: 'dialog' | 'alertdialog' = 'alertdialog') {
  const dialog = await screen.findByRole(role)
  click(within(dialog).getByRole('button', { name }))
}
