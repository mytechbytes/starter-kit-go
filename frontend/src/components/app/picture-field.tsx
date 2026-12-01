// Uploading and removing a picture, such as a person's or a team's logo.
import { UploadIcon } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { Avatar } from '@/components/app/avatar'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

const kinds = ['image/jpeg', 'image/png', 'image/webp']
/** The server's limit; checking here saves sending a file that will be refused. */
const largest = 5 * 1024 * 1024

/** What is said about each kind, in whole sentences: languages order and join their words differently. */
const wording = {
  picture: {
    upload: msg('Upload picture'), change: msg('Change picture'), remove: msg('Remove picture'), file: msg('Picture file'),
    changed: msg('Your picture is changed.'), removed: msg('Your picture is removed.'),
  },
  logo: {
    upload: msg('Upload logo'), change: msg('Change logo'), remove: msg('Remove logo'), file: msg('Logo file'),
    changed: msg('The logo is changed.'), removed: msg('The logo is removed.'),
  },
}

export function PictureField({ name, url, kind, upload, remove }: {
  /** Whose it is; its initials stand in without a picture. */
  name: string
  url: string | null
  kind: keyof typeof wording
  /** Each saves the change and shows it. */
  upload: (file: File) => Promise<unknown>
  remove: () => Promise<unknown>
}) {
  const input = useRef<HTMLInputElement>(null)
  const id = useId()
  const words = wording[kind]
  const [busy, setBusy] = useState(false)

  const run = async (change: () => Promise<unknown>, done: string) => {
    setBusy(true)
    try {
      await change()
      toast.success(done)
    } catch (error) {
      toast.error(messageOf(error))
    }
    setBusy(false)
  }
  const chosen = (file: File | undefined) => {
    if (!file) return
    if (!kinds.includes(file.type)) return toast.error(tr('Choose a JPEG, PNG or WebP picture.'))
    if (file.size > largest) return toast.error(tr('Choose a picture of at most 5 MB.'))
    void run(() => upload(file), tr(words.changed))
  }

  return (
    <div className="flex flex-wrap items-center gap-4">
      <Avatar name={name} url={url} className="size-20 rounded-2xl text-2xl" />
      <div className="grid gap-2">
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" disabled={busy} onClick={() => input.current?.click()}>
            {busy ? <Spinner /> : <UploadIcon />}
            {tr(url ? words.change : words.upload)}
          </Button>
          {url && (
            <Button type="button" variant="ghost" disabled={busy} onClick={() => void run(remove, tr(words.removed))}>
              {tr(words.remove)}
            </Button>
          )}
        </div>
        <p className="text-xs text-muted-foreground">{tr('JPEG, PNG or WebP, at most 5 MB. The middle square is used.')}</p>
        <label htmlFor={id} className="sr-only">{tr(words.file)}</label>
        <input
          id={id}
          ref={input}
          type="file"
          accept={kinds.join(',')}
          className="sr-only"
          tabIndex={-1}
          onChange={(event) => {
            chosen(event.target.files?.[0])
            event.target.value = '' // so that choosing the same file again is noticed
          }}
        />
      </div>
    </div>
  )
}
