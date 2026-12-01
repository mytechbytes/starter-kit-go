// Teams, team members and billing: screen design with nothing behind it. The samples below are for the picture only.
// To connect a section, give it a shape in api/schema.ts, records in data.json and a request in api/index.ts, as the
// other sections have, and take away its tag.
import { PlusIcon } from 'lucide-react'

import { DesignOnly, notConnected } from '@/components/app/design-only'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { RowButton } from '@/features/settings/edit-value'
import { initials } from '@/lib/format'

const teams = [
  { name: 'Design', about: '6 members · Brand and product design' },
  { name: 'Engineering', about: '12 members · Web and platform' },
  { name: 'Support', about: '4 members · Customer help' },
]
const people = [
  { name: 'Alex Foster', email: 'alex.foster@example.com', role: 'Owner' },
  { name: 'Jordan Lee', email: 'jordan.lee@example.com', role: 'Admin' },
  { name: 'Alina Reyes', email: 'alina.reyes@example.com', role: 'Member' },
]
const invoices = [
  { month: 'November 2026', amount: '$49.00' },
  { month: 'October 2026', amount: '$49.00' },
  { month: 'September 2026', amount: '$49.00' },
]

const Add = ({ label }: { label: string }) => (
  <Button className="h-10 justify-self-start rounded-full px-5" onClick={notConnected}>
    <PlusIcon />
    {label}
  </Button>
)

export function TeamsSection() {
  return (
    <SettingsPanel title="Teams" note="Groups of people who work together." tag={<DesignOnly />}>
      {teams.map((team) => (
        <SettingRow key={team.name} title={team.name} description={team.about}>
          <RowButton aria-label={`Manage ${team.name}`} onClick={notConnected}>Manage</RowButton>
        </SettingRow>
      ))}
      <div className="grid py-5"><Add label="Create team" /></div>
    </SettingsPanel>
  )
}

export function TeamMembersSection() {
  return (
    <SettingsPanel title="Team members" note="Who is in your team, and what each may do in it." tag={<DesignOnly />}>
      {people.map((person) => (
        <div key={person.email} role="group" aria-label={person.name} className="flex flex-wrap items-center gap-3 py-4">
          <span aria-hidden className="grid size-10 shrink-0 place-items-center rounded-full bg-primary-soft text-sm font-semibold text-primary-strong">
            {initials(person.name)}
          </span>
          <div className="grid min-w-0 flex-1 basis-48">
            <h3 className="font-medium">{person.name}</h3>
            <p className="truncate text-muted-foreground">{person.email}</p>
          </div>
          <span className="text-muted-foreground">{person.role}</span>
          <RowButton aria-label={`Change ${person.name}`} onClick={notConnected}>Change</RowButton>
        </div>
      ))}
      <div className="grid py-5"><Add label="Invite member" /></div>
    </SettingsPanel>
  )
}

export function BillingSection() {
  return (
    <SettingsPanel title="Billing" note="Your plan and payments." tag={<DesignOnly />}>
      <SettingRow title="Plan" description="Renews on the 1st of each month." value="Team · $49 a month">
        <RowButton aria-label="Change plan" onClick={notConnected}>Change</RowButton>
      </SettingRow>
      <SettingRow title="Payment method" description="Used for the next renewal." value="Card ending 4242">
        <RowButton aria-label="Change payment method" onClick={notConnected}>Update</RowButton>
      </SettingRow>
      <SettingRow title="Billing email" description="Where invoices are sent." value="billing@example.com">
        <RowButton aria-label="Change billing email" onClick={notConnected}>Edit</RowButton>
      </SettingRow>
      {invoices.map((invoice) => (
        <SettingRow key={invoice.month} title={`Invoice, ${invoice.month}`} description="Paid" value={invoice.amount}>
          <Button variant="ghost" aria-label={`Download the invoice for ${invoice.month}`} onClick={notConnected}>Download</Button>
        </SettingRow>
      ))}
    </SettingsPanel>
  )
}
