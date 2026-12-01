// Notifications pushed to this browser: turning them on and off, and keeping them tied to the sign-in in use.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { BellOffIcon, BellRingIcon, Trash2Icon } from 'lucide-react'
import { useEffect, useState } from 'react'

import { pushApi } from '@/api'
import { useSession } from '@/auth/session'
import { SettingRow } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { noticeKey } from '@/features/notifications/model'
import { messageOf, onDay } from '@/lib/format'
import { PushRefused, browserPush } from '@/lib/push'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

const pushKey = [noticeKey, 'push']

const usePushState = () => useQuery({ queryKey: pushKey, queryFn: pushApi.state })

/**
 * Ties this browser, if it takes notifications, to the sign-in it is used with now: nothing is sent to one whose
 * sign-in has ended. A browser someone else left taking them is told to stop. Placed once, inside the application.
 */
export function usePushUpkeep() {
  const { user, support } = useSession()
  const client = useQueryClient()
  // Looking as someone else must not touch where their notifications go.
  const looking = support !== null
  useEffect(() => {
    if (looking || !browserPush.possible()) return
    let left = false
    void (async () => {
      const subscription = await browserPush.current()
      if (!subscription || left) return
      const { registered } = await pushApi.refresh(subscription)
      if (!registered) await browserPush.unsubscribe()
      await client.invalidateQueries({ queryKey: pushKey })
    })().catch(() => {
      // Nothing to tell the reader: it is tried again the next time the application is opened.
    })
    return () => {
      left = true
    }
  }, [user.id, looking, client])
}

/** This device among those notifications are pushed to. Nothing shows where pushing is not set up. */
export function PushDevices() {
  const client = useQueryClient()
  const { data } = usePushState()
  const here = useQuery({ queryKey: [...pushKey, 'here'], queryFn: async () => (await browserPush.current()) !== null })
  const [busy, setBusy] = useState(false)
  if (!data?.available) return null
  const possible = browserPush.possible()
  const on = here.data === true && data.devices.some((d) => d.current)

  const run = async (work: () => Promise<void>) => {
    setBusy(true)
    try {
      await work()
    } catch (error) {
      toast.error(
        error instanceof PushRefused
          ? tr('The browser did not allow notifications. Change that in the browser’s settings for this site.')
          : messageOf(error),
      )
    }
    await client.invalidateQueries({ queryKey: [noticeKey] })
    setBusy(false)
  }
  const turnOn = () =>
    run(async () => {
      await pushApi.register(await browserPush.subscribe(data.publicKey))
      toast.success(tr('Notifications will show on this device.'))
    })
  const turnOff = () =>
    run(async () => {
      await browserPush.unsubscribe()
      for (const device of data.devices.filter((d) => d.current)) await pushApi.remove(device.id)
      toast.success(tr('Notifications no longer show on this device.'))
    })

  return (
    <>
      <SettingRow
        title={tr('Notifications on this device')}
        description={
          possible
            ? tr('Shown by the browser, also while the application is closed. Signing out stops them.')
            : tr('This browser cannot show them.')
        }
      >
        {possible && (
          <Button variant={on ? 'outline' : 'default'} disabled={busy} onClick={() => void (on ? turnOff() : turnOn())}>
            {busy ? <Spinner /> : on ? <BellOffIcon /> : <BellRingIcon />}
            {on ? tr('Turn off') : tr('Turn on')}
          </Button>
        )}
      </SettingRow>
      {data.devices.map((device) => (
        <SettingRow
          key={device.id}
          title={device.name || tr('A browser')}
          description={device.current ? tr('This sign-in. Added {day}.', { day: onDay(device.createdAt) }) : tr('Added {day}.', { day: onDay(device.createdAt) })}
        >
          <Button
            variant="ghost"
            size="icon"
            aria-label={tr('Stop notifications to {name}, added {day}', { name: device.name || tr('A browser'), day: onDay(device.createdAt) })}
            disabled={busy}
            onClick={() =>
              void run(async () => {
                if (device.current) await browserPush.unsubscribe()
                await pushApi.remove(device.id)
              })
            }
          >
            <Trash2Icon />
          </Button>
        </SettingRow>
      ))}
    </>
  )
}
