import { CSPProvider } from '@base-ui/react/csp-provider'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'

import App from '@/App'
import './styles.css'

const client = new QueryClient({
  defaultOptions: {
    // A refusal stays a refusal; the page offers "Try again".
    queries: { retry: false },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={client}>
      {/* No <style> elements, so that a strict Content-Security-Policy works; styles.css holds what they would add. */}
      <CSPProvider disableStyleElements>
        <BrowserRouter basename={import.meta.env.BASE_URL}>
          <App />
        </BrowserRouter>
      </CSPProvider>
    </QueryClientProvider>
  </StrictMode>,
)
