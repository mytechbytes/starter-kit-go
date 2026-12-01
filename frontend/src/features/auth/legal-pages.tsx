// Placeholders. Replace this wording with your own terms and privacy policy before anyone registers, and raise the
// version in the platform settings when it changes.
import { TriangleAlertIcon } from 'lucide-react'
import { Link } from 'react-router-dom'

import { AuthLayout } from '@/features/auth/auth-layout'
import { tr } from '@/lib/i18n'

function Placeholder({ title, covers }: { title: string; covers: string }) {
  return (
    <AuthLayout title={title} description={tr('To be written by the owner of this application.')} footer={<Link to="/register" className="font-medium text-primary-strong hover:underline">{tr('Back to registration')}</Link>}>
      <p role="note" className="flex items-start gap-2 rounded-lg bg-warning-soft p-3 text-sm text-warning-strong">
        <TriangleAlertIcon className="mt-0.5 size-4 shrink-0" aria-hidden />{tr('This is placeholder text, not a legal document.')}</p>
      <p className="text-sm text-muted-foreground">{tr('Describe here {covers}.', { covers })}</p>
    </AuthLayout>
  )
}

export const TermsPage = () => <Placeholder title={tr('Terms of service')} covers={tr('the rules for using the service, who may use it and how accounts end')} />
export const PrivacyPage = () => <Placeholder title={tr('Privacy policy')} covers={tr('what personal data is collected, why, how long it is kept and how to have it removed')} />
