import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import App from '@/app/App'
import { Providers } from '@/app/providers'
import { CrashBoundary } from '@/components/app/crash'
import { watchFaults } from '@/lib/faults'
import './styles.css'

watchFaults()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    {/* The last resort: whatever fails outside a page, the screen is not left blank. */}
    <CrashBoundary whole>
      <Providers>
        <App />
      </Providers>
    </CrashBoundary>
  </StrictMode>,
)
