// A mobile number, then the code sent to it. The same two steps sign in an account and start a new one.
import { useEffect, useState } from 'react'

import { type AuthConfig, phoneApi } from '@/api'
import { useCaptcha } from '@/components/app/captcha'
import { CheckboxField, Form, SelectField, TextField } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Notice } from '@/features/auth/auth-layout'
import { dialOptions } from '@/features/auth/countries'
import { useEnter } from '@/features/auth/use-enter'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr, trx } from '@/lib/i18n'

const numberRules = z.object({ country: z.string(), phone: z.string().trim().min(1, msg('Enter your mobile number.')) })
const codeRules = z.object({ code: z.string().trim().regex(/^\d{6}$/, msg('Enter the 6 digits.')), remember: z.boolean() })

/** Counts down the seconds until `until`. */
function useSecondsLeft(until: number) {
  const left = () => Math.max(0, Math.ceil((until - Date.now()) / 1000))
  const [seconds, setSeconds] = useState(left)
  useEffect(() => {
    setSeconds(left())
    const timer = setInterval(() => setSeconds(left()), 1000)
    return () => clearInterval(timer)
  }, [until]) // eslint-disable-line react-hooks/exhaustive-deps
  return seconds
}

/** `link` connects a waiting provider once signed in. */
export function PhoneForm({ mobile, link }: { mobile: NonNullable<AuthConfig['mobile']>; link?: boolean }) {
  const enter = useEnter()
  const [sent, setSent] = useState<{ phone: string; country: string; resendAt: number } | null>(null)
  const [busy, setBusy] = useState(false)
  const wait = useSecondsLeft(sent?.resendAt ?? 0)
  const human = useCaptcha('phone_code')

  const send = async (phone: string, country: string) => {
    const answer = await human.check((captchaToken) => phoneApi.requestCode({ phone, country, captchaToken }))
    setSent({ phone: answer.phone, country, resendAt: Date.now() + answer.resendAfterSeconds * 1000 })
  }

  if (!sent) {
    return (
      <Form key="number" schema={numberRules} defaultValues={{ country: mobile.defaultCountry, phone: '' }} submitLabel={tr('Send me a code')} onSubmit={({ phone, country }) => send(phone, country)}>
        <SelectField name="country" label={tr('Country')} options={dialOptions(mobile.countries)} />
        <TextField name="phone" label={tr('Mobile number')} type="tel" autoComplete="tel-national" autoFocus />
        {human.widget}
      </Form>
    )
  }
  return (
    <div className="grid gap-4">
      <Notice>
        {trx('We sent a code to {phone}.', { phone: <strong>{sent.phone}</strong> })}
      </Notice>
      <Form
        key="code"
        schema={codeRules}
        defaultValues={{ code: '', remember: false }}
        submitLabel={tr('Continue')}
        onSubmit={async ({ code, remember }) => enter(await phoneApi.verifyCode({ phone: sent.phone, code, remember, link }))}
      >
        <TextField name="code" label={tr('Code')} inputMode="numeric" autoComplete="one-time-code" maxLength={6} autoFocus />
        <CheckboxField name="remember" label={tr('Remember me on this device')} />
      </Form>
      {human.widget}
      <div className="flex flex-wrap justify-between gap-2">
        <Button
          variant="link"
          className="px-0 text-primary-strong"
          disabled={wait > 0 || busy}
          onClick={async () => {
            setBusy(true)
            try {
              await send(sent.phone, sent.country)
              toast.success(tr('A new code is on its way.'))
            } catch (error) {
              toast.error(messageOf(error))
            }
            setBusy(false)
          }}
        >
          {wait > 0 ? tr('Send a new code in {wait}s', { wait }) : tr('Send a new code')}
        </Button>
        <Button variant="link" className="px-0 text-primary-strong" onClick={() => setSent(null)}>{tr('Use a different number')}</Button>
      </div>
    </div>
  )
}
