import { useEffect } from 'react'

/**
 * Names the browser's tab after the page's main heading, whichever screen draws it and whenever it changes: each page
 * says what it is (WCAG 2.4.2), in the language it is shown in.
 */
export function usePageTitle(application: string) {
  useEffect(() => {
    const name = () => {
      const heading = document.querySelector('h1')?.textContent?.trim()
      const title = heading ? `${heading} · ${application}` : application
      if (document.title !== title) document.title = title
    }
    name()
    const watching = new MutationObserver(name)
    watching.observe(document.body, { subtree: true, childList: true, characterData: true })
    return () => watching.disconnect()
  }, [application])
}
