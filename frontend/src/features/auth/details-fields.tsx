// What someone says about themselves when joining: the same on the registration page and when finishing after a mobile
// number or provider.
import { Link } from 'react-router-dom'

import { CheckboxField, SelectField, TextField } from '@/components/app/form'
import { countryOptions } from '@/features/auth/countries'
import { z } from '@/lib/zod'
import { msg, tr, trx } from '@/lib/i18n'

const short = z.string().trim().max(80, msg('Use at most 80 characters.'))

/** `required` names the optional fields this installation insists on. */
export function detailRules(required: string[], emailNeeded: boolean) {
  const field = (name: string, missing: string) => (required.includes(name) ? short.min(1, missing) : short)
  const email = z.string().trim()
  return z.object({
    firstName: short.min(1, msg('Enter your first name.')),
    lastName: field('lastName', msg('Enter your last name.')),
    email:
      emailNeeded || required.includes('email')
        ? z.email(msg('Enter a valid email address.'))
        : email.refine((v) => v === '' || z.email().safeParse(v).success, msg('Enter a valid email address.')),
    company: field('company', msg('Enter your company.')),
    jobTitle: field('jobTitle', msg('Enter your job title.')),
    country: field('country', msg('Choose your country.')),
    acceptTerms: z.boolean().refine((v) => v, msg('Accept the terms and the privacy policy to continue.')),
  })
}

export const emptyDetails = { firstName: '', lastName: '', email: '', company: '', jobTitle: '', country: '', acceptTerms: false }

export function NameFields() {
  return (
    <div className="grid grid-cols-2 items-start gap-3">
      <TextField name="firstName" label={tr('First name')} autoComplete="given-name" autoFocus />
      <TextField name="lastName" label={tr('Last name')} autoComplete="family-name" />
    </div>
  )
}

/** Fields shown only where they are required. */
export function ExtraFields({ required }: { required: string[] }) {
  return (
    <>
      {required.includes('company') && <TextField name="company" label={tr('Company')} autoComplete="organization" />}
      {required.includes('jobTitle') && <TextField name="jobTitle" label={tr('Job title')} autoComplete="organization-title" />}
      {required.includes('country') && <SelectField name="country" label={tr('Country')} options={countryOptions()} />}
    </>
  )
}

const legal = 'font-medium text-primary-strong underline'

export function TermsField() {
  return (
    <CheckboxField name="acceptTerms">
      {trx('I accept the {terms} and the {privacy}.', {
        terms: <Link to="/terms" target="_blank" rel="noopener" className={legal}>{tr('terms')}</Link>,
        privacy: <Link to="/privacy" target="_blank" rel="noopener" className={legal}>{tr('privacy policy')}</Link>,
      })}
    </CheckboxField>
  )
}
