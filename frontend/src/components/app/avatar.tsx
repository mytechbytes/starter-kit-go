// A person's picture, or their initials where there is none.
import { initials } from '@/lib/format'
import { cn } from '@/lib/utils'

/** Give the size and text size in `className`. The picture is decoration: the name is written beside it. */
export function Avatar({ name, url, className }: { name: string; url: string | null; className?: string }) {
  const shape = cn('size-9 shrink-0 rounded-full text-sm', className)
  return url ? (
    <img src={url} alt="" className={cn(shape, 'object-cover')} />
  ) : (
    // Drawn by the style, so that they are not words of whatever the picture sits in: a button is named by what it says,
    // and "AB Asha Bose" says nothing more than the name.
    <span
      aria-hidden
      data-initials={initials(name)}
      className={cn(shape, 'grid place-items-center bg-primary-soft font-semibold text-primary-strong before:content-[attr(data-initials)]')}
    />
  )
}
