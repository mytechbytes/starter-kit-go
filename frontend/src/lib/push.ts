// This browser's side of pushed notifications: asking the browser, and telling it to stop.

export interface BrowserSubscription {
  endpoint: string
  p256dh: string
  auth: string
}

/** The person said no, to the browser. Only they can change that, in the browser's own settings. */
export class PushRefused extends Error {}

/** The server's public key as the browser wants it. */
function bytes(key: string) {
  const plain = atob(key.replace(/-/g, '+').replace(/_/g, '/'))
  return Uint8Array.from(plain, (c) => c.charCodeAt(0))
}

function described(subscription: PushSubscription | null | undefined): BrowserSubscription | null {
  const { endpoint, keys } = subscription?.toJSON() ?? {}
  return endpoint && keys?.p256dh && keys.auth ? { endpoint, p256dh: keys.p256dh, auth: keys.auth } : null
}

const held = async () => (await navigator.serviceWorker.getRegistration('/'))?.pushManager.getSubscription()

/** The browser, as the screens use it. Tests put something else in its place. */
export const browserPush = {
  /** Whether this browser can be pushed to at all. It also needs https, or the developer's own machine. */
  possible: () => typeof window !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window,

  /** What this browser is pushed to now, or nothing. */
  async current(): Promise<BrowserSubscription | null> {
    if (!browserPush.possible()) return null
    return described(await held())
  },

  /** Asks the browser to be pushed to. Call it from a click: browsers ask the person only then. */
  async subscribe(publicKey: string): Promise<BrowserSubscription> {
    if ((await Notification.requestPermission()) !== 'granted') throw new PushRefused()
    await navigator.serviceWorker.register('/sw.js', { scope: '/' })
    const ready = await navigator.serviceWorker.ready
    const before = await ready.pushManager.getSubscription()
    // One made for another key, as after the key was changed, is no use.
    const wanted = bytes(publicKey)
    const key = before?.options.applicationServerKey
    const same = key && String(new Uint8Array(key)) === String(wanted)
    if (before && !same) await before.unsubscribe()
    const made = before && same ? before : await ready.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: wanted })
    const subscription = described(made)
    if (!subscription) throw new Error('This browser did not give a usable subscription.')
    return subscription
  },

  /** Stops pushing to this browser, as when its person signs out. It never fails: there may be nothing to stop. */
  async unsubscribe() {
    try {
      if (browserPush.possible()) await (await held())?.unsubscribe()
    } catch {
      // The server stops sending to a sign-in that has ended whether or not the browser forgets.
    }
  },
}
