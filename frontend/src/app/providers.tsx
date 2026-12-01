// What every screen stands inside. The tests put the application in their own.
import { CSPProvider } from '@base-ui/react/csp-provider'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { BrowserRouter } from 'react-router-dom'

const client = new QueryClient({
  defaultOptions: {
    // A refusal stays a refusal; the page offers "Try again".
    queries: { retry: false },
  },
})

export function Providers({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>
      {/* No <style> elements, so that a strict Content-Security-Policy works; styles.css holds what they would add. */}
      <CSPProvider disableStyleElements>
        <BrowserRouter basename={import.meta.env.BASE_URL}>{children}</BrowserRouter>
      </CSPProvider>
    </QueryClientProvider>
  )
}
