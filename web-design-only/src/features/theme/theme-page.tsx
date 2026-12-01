// The colour system on one page, to check a change to theme.css at a glance.
import { CircleCheckIcon, InfoIcon, TriangleAlertIcon } from 'lucide-react'

import { PageHeader, Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

const colours = [
  { name: 'Primary', hex: '#2563EB', shade: 'Blue 600', use: 'Main brand colour, primary buttons, links and key actions.', swatch: 'bg-chart-1' },
  { name: 'Secondary', hex: '#64748B', shade: 'Slate 500', use: 'Supporting interface, borders, secondary buttons and neutral elements.', swatch: 'bg-neutral' },
  { name: 'Accent', hex: '#10B981', shade: 'Emerald 500', use: 'Success states, positive trends and growth.', swatch: 'bg-success' },
  { name: 'Tertiary', hex: '#F59E0B', shade: 'Amber 500', use: 'Warnings, highlights and important alerts.', swatch: 'bg-warning' },
]

export default function ThemePage() {
  return (
    <>
      <PageHeader title="Theme" description="Four colours, each with one job. Change them in theme.css." />
      <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {colours.map((c) => (
          <li key={c.name}>
            <Card className="h-full">
              <CardContent className="grid gap-3">
                <span className={`h-20 rounded-lg ${c.swatch}`} />
                <div>
                  <h2 className="font-semibold">{c.name}</h2>
                  <p className="text-muted-foreground">{c.hex} · {c.shade}</p>
                </div>
                <p>{c.use}</p>
              </CardContent>
            </Card>
          </li>
        ))}
      </ul>
      <Card>
        <CardHeader>
          <CardTitle>In use</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <Button>Primary button</Button>
            <Button variant="secondary">Secondary</Button>
            <Button variant="outline">Outline</Button>
            <Button variant="ghost">Ghost</Button>
            <Button variant="destructive">Delete</Button>
            <Button variant="link">Primary link →</Button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Status tone="info">Information</Status>
            <Status tone="good">Success</Status>
            <Status tone="warn">Warning</Status>
            <Status tone="bad">Problem</Status>
            <Status tone="plain">Neutral</Status>
          </div>
          <div className="grid gap-2">
            <p className="flex items-center gap-2 rounded-lg bg-primary-soft p-3 text-primary-strong"><InfoIcon className="size-4" aria-hidden />A new version is available.</p>
            <p className="flex items-center gap-2 rounded-lg bg-success-soft p-3 text-success-strong"><CircleCheckIcon className="size-4" aria-hidden />Your changes are saved.</p>
            <p className="flex items-center gap-2 rounded-lg bg-warning-soft p-3 text-warning-strong"><TriangleAlertIcon className="size-4" aria-hidden />Your plan renews in three days.</p>
          </div>
        </CardContent>
      </Card>
    </>
  )
}
