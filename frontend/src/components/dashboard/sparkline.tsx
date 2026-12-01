import { cn } from '@/lib/utils'

const width = 100
const height = 32

/** The shape of a trend, without axes. It takes the text colour. */
export function Sparkline({ values, label, className }: { values: number[]; label: string; className?: string }) {
  if (values.length < 2) return null
  const low = Math.min(...values)
  const span = Math.max(...values) - low || 1
  const points = values.map((v, i) => `${((i / (values.length - 1)) * width).toFixed(2)},${(height - 2 - ((v - low) / span) * (height - 4)).toFixed(2)}`)
  const line = `M${points.join('L')}`
  return (
    <svg role="img" aria-label={label} viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" className={cn('h-8 w-full', className)}>
      <path d={`${line}L${width},${height}L0,${height}Z`} fill="currentColor" opacity="0.1" />
      <path d={line} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}
