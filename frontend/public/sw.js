// Shows the notifications this application pushes to the browser, and opens the application at what they tell of.
// It does nothing else: pages and files are never answered from here.

self.addEventListener('install', () => {
  self.skipWaiting()
})

self.addEventListener('activate', (event) => {
  event.waitUntil(self.clients.claim())
})

// Only a path within this application is followed, whatever a message says.
function within(link) {
  const here = self.location.origin
  try {
    const url = new URL(typeof link === 'string' && link ? link : '/notifications', here)
    return url.origin === here ? url.href : here + '/notifications'
  } catch {
    return here + '/notifications'
  }
}

self.addEventListener('push', (event) => {
  let message = {}
  try {
    message = event.data ? event.data.json() : {}
  } catch {
    // Something not ours: browsers insist that a push shows a notification, so say there is news.
  }
  event.waitUntil(
    self.registration.showNotification(message.title || self.location.host, {
      body: message.body || '',
      // One for each piece of news: a repeat replaces what it repeats.
      tag: message.id || undefined,
      data: { url: within(message.link) },
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = within(event.notification.data && event.notification.data.url)
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then(async (windows) => {
      const open = windows[0]
      if (!open) return self.clients.openWindow(url)
      await open.focus()
      return open.navigate(url).catch(() => self.clients.openWindow(url))
    }),
  )
})
