// The dashboard's charts. Colours come from theme.css; words stay in text colours.
import { Area, Bar, BarChart, CartesianGrid, ComposedChart, Line, Pie, PieChart, XAxis, YAxis } from 'recharts'

import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from '@/components/ui/chart'
import { compact, number } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'

export interface Comparison {
  label: string
  current: number
  previous: number
}

const comparison = {
  current: { label: msg('This period'), color: 'var(--chart-1)' },
  previous: { label: msg('Previous period'), color: 'var(--chart-4)' },
} satisfies ChartConfig

/** This period against the one before, with the latest value written at the end of its line. */
export function ComparisonChart({ points }: { points: Comparison[] }) {
  const last = points.length - 1
  return (
    <div className="flex flex-1 flex-col gap-2">
      <ul className="flex flex-wrap justify-end gap-4 text-xs text-muted-foreground">
        <li className="flex items-center gap-1.5"><span aria-hidden className="h-0.5 w-4 rounded-full bg-chart-1" />{tr('This period')}</li>
        <li className="flex items-center gap-1.5"><span aria-hidden className="w-4 border-t-2 border-dashed border-chart-4" />{tr('Previous period')}</li>
      </ul>
      <ChartContainer config={{ current: { ...comparison.current, label: tr(comparison.current.label) }, previous: { ...comparison.previous, label: tr(comparison.previous.label) } }} className="aspect-auto min-h-60 w-full flex-1">
        <ComposedChart data={points} margin={{ top: 28, right: 24, left: 0, bottom: 0 }} accessibilityLayer>
          <CartesianGrid vertical={false} />
          <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} minTickGap={32} />
          <YAxis tickLine={false} axisLine={false} width={44} tickFormatter={compact} />
          <ChartTooltip content={<ChartTooltipContent indicator="line" />} />
          <Line dataKey="previous" type="monotone" stroke="var(--color-previous)" strokeWidth={2} strokeDasharray="5 5" dot={false} isAnimationActive={false} />
          <Area
            dataKey="current"
            type="monotone"
            stroke="var(--color-current)"
            strokeWidth={2}
            fill="var(--color-current)"
            fillOpacity={0.1}
            isAnimationActive={false}
            dot={({ key, cx, cy, index, value }) =>
              index === last ? (
                <g key={key}>
                  <circle cx={cx} cy={cy} r={5} fill="var(--card)" stroke="var(--color-current)" strokeWidth={2.5} />
                  <text x={cx} y={(cy ?? 0) - 12} textAnchor="end" className="fill-foreground text-xs font-semibold">
                    {compact(Array.isArray(value) ? value[1] : Number(value))}
                  </text>
                </g>
              ) : (
                <g key={key} />
              )
            }
          />
        </ComposedChart>
      </ChartContainer>
    </div>
  )
}

/** One series as columns. */
export function ColumnChart({ points, name }: { points: { label: string; value: number }[]; name: string }) {
  const config = { value: { label: name, color: 'var(--chart-2)' } } satisfies ChartConfig
  return (
    <ChartContainer config={config} className="aspect-auto min-h-36 w-full flex-1">
      <BarChart data={points} margin={{ top: 4, right: 0, left: 0, bottom: 0 }} barCategoryGap={2} accessibilityLayer>
        <XAxis dataKey="label" tickLine={false} axisLine={false} tickMargin={8} minTickGap={24} />
        <ChartTooltip content={<ChartTooltipContent />} />
        <Bar dataKey="value" fill="var(--color-value)" radius={[4, 4, 0, 0]} maxBarSize={24} isAnimationActive={false} />
      </BarChart>
    </ChartContainer>
  )
}

export interface Share {
  name: string
  value: number
}

/** Parts of a whole: at most three, then fold the rest into one called "Other" before passing them. */
export function DonutChart({ parts, total, totalLabel }: { parts: Share[]; total: string; totalLabel: string }) {
  const sum = parts.reduce((all, p) => all + p.value, 0) || 1
  const percent = (value: number) => `${Math.round((value / sum) * 100)}%`
  const config = Object.fromEntries(parts.map((p, i) => [p.name, { label: p.name, color: `var(--chart-${i + 1})` }])) satisfies ChartConfig
  const data = parts.map((p, i) => ({ ...p, fill: `var(--chart-${i + 1})` }))
  return (
    <div className="flex flex-1 flex-wrap items-center justify-center gap-6">
      <div className="relative size-40 shrink-0">
        <ChartContainer config={config} className="aspect-square size-40" initialDimension={{ width: 160, height: 160 }}>
          <PieChart accessibilityLayer>
            <ChartTooltip content={<ChartTooltipContent hideLabel nameKey="name" />} />
            <Pie data={data} dataKey="value" nameKey="name" innerRadius={52} outerRadius={76} startAngle={90} endAngle={-270} stroke="var(--card)" strokeWidth={2} isAnimationActive={false} />
          </PieChart>
        </ChartContainer>
        <div className="pointer-events-none absolute inset-0 grid place-content-center text-center">
          <span className="text-2xl font-bold">{total}</span>
          <span className="text-xs text-muted-foreground">{totalLabel}</span>
        </div>
      </div>
      <ul aria-label={tr('Shares')} className="grid min-w-36 flex-1 divide-y">
        {data.map((p) => (
          <li key={p.name} className="flex items-center gap-3 py-2.5">
            <span aria-hidden className="size-3 rounded-full" style={{ backgroundColor: p.fill }} />
            <span className="flex-1">{p.name}</span>
            <strong className="tabular-nums" title={number(p.value)}>{percent(p.value)}</strong>
          </li>
        ))}
      </ul>
    </div>
  )
}
