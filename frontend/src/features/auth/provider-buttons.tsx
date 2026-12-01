// Signing in with Google, Microsoft or Apple. These are links: the browser itself goes to the provider and comes back.
import { type ProviderName, providerStartUrl } from '@/api'
import { buttonVariants } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { tr } from '@/lib/i18n'

export const providerLabels: Record<ProviderName, string> = { google: 'Google', microsoft: 'Microsoft', apple: 'Apple' }

export function ProviderButtons({ providers, next, link }: { providers: ProviderName[]; next?: string; link?: boolean }) {
  if (providers.length === 0) return null
  return (
    <div className="grid gap-3">
      <div className="flex items-center gap-3 text-xs text-muted-foreground">
        <Separator className="flex-1" />{tr('or')}<Separator className="flex-1" />
      </div>
      {providers.map((provider) => (
        <a key={provider} href={providerStartUrl(provider, { next, link })} className={buttonVariants({ variant: 'outline' })}>{tr('Continue with {provider}', { provider: providerLabels[provider] })}
        </a>
      ))}
    </div>
  )
}
